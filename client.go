package pushimo

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	mrand "math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is the Pushimo API v1 base URL.
const DefaultBaseURL = "https://api.pushimo.com/v1/"

const (
	maxRetryAfter = 60
	maxBodyBytes  = 1 << 20
)

// Client calls the Pushimo API. It is safe for concurrent use.
type Client struct {
	apiKey     string
	baseURL    string
	source     string
	timeout    time.Duration
	maxRetries int
	appInfo    string
	httpClient *http.Client
	sleep      func(context.Context, time.Duration) error
}

// Option configures a Client.
type Option func(*Client) error

// WithSource sets the default source for every send.
func WithSource(source string) Option {
	return func(c *Client) error { c.source = source; return nil }
}

// WithTimeout sets the timeout of each attempt (default 10 s).
func WithTimeout(d time.Duration) Option {
	return func(c *Client) error {
		if d <= 0 {
			return configError("invalid_option", "timeout must be positive.")
		}
		c.timeout = d
		return nil
	}
}

// WithMaxRetries sets how many extra attempts follow a retryable failure (default 2, 0 disables).
func WithMaxRetries(n int) Option {
	return func(c *Client) error {
		if n < 0 {
			return configError("invalid_option", "max retries must be 0 or more.")
		}
		c.maxRetries = n
		return nil
	}
}

// WithHTTPClient uses your own *http.Client (proxies, custom transport). Its redirects are never followed.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) error {
		if h == nil {
			return configError("invalid_option", "http client must not be nil.")
		}
		copied := *h
		copied.CheckRedirect = noRedirect
		c.httpClient = &copied
		return nil
	}
}

// WithAppInfo appends your application name and version to the X-Pushimo-Client header, e.g. "billing/3.2".
func WithAppInfo(info string) Option {
	return func(c *Client) error { c.appInfo = info; return nil }
}

// WithBaseURL is for local testing only. It must be https:// (http:// only for localhost).
func WithBaseURL(base string) Option {
	return func(c *Client) error {
		u, err := url.Parse(base)
		local := err == nil && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")
		if err != nil || u.Host == "" || !(u.Scheme == "https" || (u.Scheme == "http" && local)) {
			return configError("invalid_base_url", "base URL must be an https:// URL (http:// is allowed only for localhost).")
		}
		c.baseURL = strings.TrimRight(base, "/") + "/"
		return nil
	}
}

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// NewClient creates a client. An empty apiKey reads the PUSHIMO_API_KEY environment variable.
func NewClient(apiKey string, opts ...Option) (*Client, error) {
	key := strings.TrimSpace(apiKey)
	if key == "" {
		key = strings.TrimSpace(os.Getenv("PUSHIMO_API_KEY"))
	}
	switch {
	case key == "":
		return nil, configError("missing_api_key", "No API key. Pass your Pushimo API key (pak_live_…) or set PUSHIMO_API_KEY.")
	case strings.HasPrefix(strings.ToUpper(key), "PUSHIMO-"):
		return nil, configError("unsupported_credential", "This is a User Key: it only links phones. Use an API key (pak_live_…) from your Pushimo dashboard.")
	case strings.HasPrefix(key, "pwk_"):
		return nil, configError("unsupported_credential", "This is a WordPress site key: it only works in the Pushimo WordPress plugin. Use an API key (pak_live_…).")
	case strings.HasPrefix(key, "pat_") || strings.HasPrefix(key, "prt_"):
		return nil, configError("unsupported_credential", "App tokens cannot send notifications. Use an API key (pak_live_…).")
	}
	c := &Client{
		apiKey:     key,
		baseURL:    DefaultBaseURL,
		timeout:    10 * time.Second,
		maxRetries: 2,
		httpClient: &http.Client{CheckRedirect: noRedirect},
		sleep:      sleepCtx,
	}
	for _, opt := range opts {
		if err := opt(c); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// String never includes the API key.
func (c *Client) String() string {
	return fmt.Sprintf("pushimo.Client{baseURL: %q, source: %q}", c.baseURL, c.source)
}

// GoString never includes the API key (used by %#v).
func (c *Client) GoString() string { return c.String() }

// SendOption configures one Send call.
type SendOption func(*sendOptions)

type sendOptions struct{ idempotencyKey string }

// WithIdempotencyKey uses your own Idempotency-Key instead of a new random one.
func WithIdempotencyKey(key string) SendOption {
	return func(o *sendOptions) { o.idempotencyKey = key }
}

// Send sends a notification to the account's phones (POST /v1/push).
//
// The result means the notification was accepted and queued, not that a phone received it.
func (c *Client) Send(ctx context.Context, n *Notification, opts ...SendOption) (*SendResult, error) {
	body, err := buildSendBody(n, c.source)
	if err != nil {
		return nil, err
	}
	o := sendOptions{}
	for _, opt := range opts {
		opt(&o)
	}
	if o.idempotencyKey == "" {
		o.idempotencyKey = uuid4()
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(body); err != nil {
		return nil, validationError("body", "the notification could not be encoded as JSON.")
	}
	var data wireSendResult
	resp, err := c.do(ctx, http.MethodPost, "push", bytes.TrimRight(buf.Bytes(), "\n"), o.idempotencyKey, &data)
	if err != nil {
		return nil, err
	}
	return &SendResult{
		ID: data.ID, SourceID: data.SourceID, Status: data.Status, Deduplicated: data.Deduplicated,
		Devices: data.Devices, Quota: quotaFrom(resp.header), RateLimit: rateLimitFrom(resp.header),
		RequestID: resp.requestID,
	}, nil
}

// Account returns the account behind the API key: name, API plan, usage and phones (GET /v1/account).
func (c *Client) Account(ctx context.Context) (*Account, error) {
	var w wireAccount
	resp, err := c.do(ctx, http.MethodGet, "account", nil, "", &w)
	if err != nil {
		return nil, err
	}
	a := &Account{
		ID: w.Account.ID, Name: w.Account.Name, Email: w.Account.Email,
		Plan:         Plan{Key: w.Plan.Key, Name: w.Plan.Name, Paid: w.Plan.Paid},
		Entitlements: w.Entitlements.toModel(),
		DeviceLimit:  w.Devices.Limit, DevicesUsed: w.Devices.Used,
		Devices:     make([]Device, 0, len(w.Devices.List)),
		HistoryDays: w.HistoryDays, UpgradeURL: w.UpgradeURL, RequestID: resp.requestID,
	}
	for _, d := range w.Devices.List {
		model := ""
		if d.Model != nil {
			model = *d.Model
		}
		a.Devices = append(a.Devices, Device{ID: d.ID, Name: d.Name, Platform: d.Platform, Model: model, PushEnabled: d.PushEnabled})
	}
	return a, nil
}

// Usage returns the plan period, limits and usage of the API product (GET /v1/usage).
func (c *Client) Usage(ctx context.Context) (*Usage, error) {
	var w wireEntitlements
	resp, err := c.do(ctx, http.MethodGet, "usage", nil, "", &w)
	if err != nil {
		return nil, err
	}
	return &Usage{Entitlements: w.toModel(), RequestID: resp.requestID}, nil
}

type reply struct {
	header    http.Header
	requestID string
}

func (c *Client) do(ctx context.Context, method, path string, body []byte, idempotencyKey string, out any) (*reply, error) {
	for attempt := 1; ; attempt++ {
		r, err := c.attempt(ctx, method, path, body, idempotencyKey, out)
		if err == nil {
			return r, nil
		}
		var pe *Error
		if !errors.As(err, &pe) || ctx.Err() != nil {
			return nil, err
		}
		wait, retry := c.retryDelay(pe, attempt)
		if !retry {
			return nil, err
		}
		if serr := c.sleep(ctx, wait); serr != nil {
			return nil, serr
		}
	}
}

func (c *Client) attempt(ctx context.Context, method, path string, body []byte, idempotencyKey string, out any) (*reply, error) {
	actx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(actx, method, c.baseURL+path, reader)
	if err != nil {
		return nil, configError("invalid_base_url", "could not build the request URL.")
	}
	client := "pushimo-go/" + Version
	if c.appInfo != "" {
		client += " " + c.appInfo
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Pushimo-Client", client)
	req.Header.Set("User-Agent", client)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}

	resp, err := c.httpClient.Do(req)
	if err == nil {
		defer resp.Body.Close()
	}
	var raw []byte
	if err == nil {
		raw, err = io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err() // cancelled by the caller: not an SDK error, not retried
		}
		if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
			return nil, &Error{Type: TimeoutError, Code: "timeout", Message: "Pushimo did not answer in time. Check your connection and try again.", Err: err}
		}
		return nil, &Error{Type: ConnectionError, Code: "connection_error", Message: "Could not reach Pushimo. Check your connection and try again.", Err: err}
	}

	var root struct {
		Data  json.RawMessage `json:"data"`
		Error *struct {
			Code    string         `json:"code"`
			Message string         `json:"message"`
			Details map[string]any `json:"details"`
		} `json:"error"`
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
	}
	parsed := json.Unmarshal(raw, &root) == nil
	requestID := root.Meta.RequestID
	if requestID == "" {
		requestID = resp.Header.Get("X-Request-Id")
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		e := &Error{Type: errorTypeForStatus(resp.StatusCode), HTTPStatus: resp.StatusCode, RequestID: requestID, Quota: quotaFrom(resp.Header), Details: map[string]any{}}
		if parsed && root.Error != nil && root.Error.Code != "" {
			e.Code, e.Message = root.Error.Code, root.Error.Message
			if root.Error.Details != nil {
				e.Details = root.Error.Details
			}
		} else {
			e.Code = "http_" + strconv.Itoa(resp.StatusCode)
		}
		if e.Message == "" {
			if resp.StatusCode >= 500 {
				e.Message = fmt.Sprintf("Pushimo is having a problem right now (HTTP %d). Please try again in a minute.", resp.StatusCode)
			} else {
				e.Message = fmt.Sprintf("The request failed with HTTP %d.", resp.StatusCode)
			}
		}
		if f, ok := e.Details["field"].(string); ok {
			e.Field = f
		}
		if v, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && v >= 0 {
			e.RetryAfter = v
		} else if v, ok := e.Details["retry_after"].(float64); ok {
			e.RetryAfter = int(v)
		}
		return nil, e
	}

	if !parsed || len(root.Data) == 0 || root.Data[0] != '{' || json.Unmarshal(root.Data, out) != nil {
		return nil, &Error{Type: ServerError, Code: "invalid_response", Message: "Pushimo sent a response the SDK could not read.", HTTPStatus: resp.StatusCode, RequestID: requestID}
	}
	return &reply{header: resp.Header, requestID: requestID}, nil
}

// retryDelay implements CONFORMANCE.md §7.
func (c *Client) retryDelay(e *Error, attempt int) (time.Duration, bool) {
	if attempt > c.maxRetries {
		return 0, false
	}
	switch {
	case e.Type == ConnectionError || e.Type == TimeoutError:
	case e.HTTPStatus == 409 || e.HTTPStatus == 429 || e.HTTPStatus == 500 || e.HTTPStatus == 502 || e.HTTPStatus == 503 || e.HTTPStatus == 504:
	default:
		return 0, false
	}
	if e.RetryAfter > 0 {
		if e.RetryAfter > maxRetryAfter {
			return 0, false
		}
		return time.Duration(e.RetryAfter) * time.Second, true
	}
	base := math.Min(8, 0.5*math.Pow(2, float64(attempt-1)))
	return time.Duration(base * (0.75 + mrand.Float64()*0.5) * float64(time.Second)), true
}

func isTimeout(err error) bool {
	var t interface{ Timeout() bool }
	return errors.As(err, &t) && t.Timeout()
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func quotaFrom(h http.Header) *Quota {
	limit, err1 := strconv.Atoi(h.Get("X-Pushimo-Quota-Limit"))
	remaining, err2 := strconv.Atoi(h.Get("X-Pushimo-Quota-Remaining"))
	if err1 != nil || err2 != nil {
		return nil
	}
	return &Quota{Limit: limit, Remaining: remaining, Reset: parseTime(h.Get("X-Pushimo-Quota-Reset"))}
}

func rateLimitFrom(h http.Header) *RateLimit {
	limit, err1 := strconv.Atoi(h.Get("X-RateLimit-Limit"))
	remaining, err2 := strconv.Atoi(h.Get("X-RateLimit-Remaining"))
	reset, err3 := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return nil
	}
	return &RateLimit{Limit: limit, Remaining: remaining, Reset: reset}
}

func uuid4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
