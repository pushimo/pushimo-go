package pushimo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Runs the shared fixtures (spec/fixtures/cases.json, CONFORMANCE.md) through a mock RoundTripper.

type fixtureFile struct {
	APIKey string           `json:"api_key"`
	Cases  []map[string]any `json:"cases"`
}

var uuid4Re = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

type recorded struct {
	req  *http.Request
	body []byte
}

type mockRT struct {
	responses []map[string]any
	calls     []recorded
}

func (m *mockRT) RoundTrip(r *http.Request) (*http.Response, error) {
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
	}
	m.calls = append(m.calls, recorded{r, body})
	if len(m.responses) == 0 {
		return nil, errors.New("mock: no response left")
	}
	next := m.responses[0]
	m.responses = m.responses[1:]
	switch next["transport"] {
	case "network_error":
		return nil, errors.New("simulated network error")
	case "timeout":
		<-r.Context().Done()
		return nil, r.Context().Err()
	}
	h := http.Header{}
	if hs, ok := next["headers"].(map[string]any); ok {
		for k, v := range hs {
			h.Set(k, fmt.Sprint(v))
		}
	}
	var raw string
	if s, ok := next["raw_body"].(string); ok {
		raw = s
	} else {
		b, _ := json.Marshal(next["body"])
		raw = string(b)
	}
	return &http.Response{StatusCode: int(next["status"].(float64)), Header: h, Body: io.NopCloser(strings.NewReader(raw)), Request: r}, nil
}

func iso(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

func nz[T comparable](v T) any {
	var zero T
	if v == zero {
		return nil
	}
	return v
}

func canonQuota(q *Quota) any {
	if q == nil {
		return nil
	}
	return map[string]any{"limit": q.Limit, "remaining": q.Remaining, "reset": iso(q.Reset)}
}

func canonEnt(e Entitlements) map[string]any {
	return map[string]any{
		"plan": e.Plan, "status": e.Status, "period_start": iso(e.PeriodStart), "period_end": iso(e.PeriodEnd),
		"cancel_at_period_end": e.CancelAtPeriodEnd,
		"limits":               map[string]any{"notifications": e.NotificationLimit, "send_rate_per_minute": e.SendRatePerMinute},
		"usage":                map[string]any{"notifications": e.NotificationsUsed},
	}
}

func canonical(r any) any {
	switch v := r.(type) {
	case *SendResult:
		var rl any
		if v.RateLimit != nil {
			rl = map[string]any{"limit": v.RateLimit.Limit, "remaining": v.RateLimit.Remaining, "reset": v.RateLimit.Reset}
		}
		return map[string]any{
			"id": v.ID, "source_id": v.SourceID, "status": v.Status, "deduplicated": v.Deduplicated,
			// Go has no null int: an absent count reads 0 (fixtures' null is compared as 0).
			"devices": v.Devices, "quota": canonQuota(v.Quota), "rate_limit": rl, "request_id": nz(v.RequestID),
		}
	case *Account:
		list := []any{}
		for _, d := range v.Devices {
			list = append(list, map[string]any{"id": d.ID, "name": d.Name, "platform": d.Platform, "model": nz(d.Model), "push_enabled": d.PushEnabled})
		}
		return map[string]any{
			"account":      map[string]any{"id": v.ID, "name": v.Name, "email": v.Email},
			"plan":         map[string]any{"key": v.Plan.Key, "name": v.Plan.Name, "paid": v.Plan.Paid},
			"entitlements": canonEnt(v.Entitlements),
			"devices":      map[string]any{"limit": v.DeviceLimit, "used": v.DevicesUsed, "list": list},
			"history_days": v.HistoryDays, "upgrade_url": v.UpgradeURL, "request_id": nz(v.RequestID),
		}
	case *Usage:
		m := canonEnt(v.Entitlements)
		m["request_id"] = nz(v.RequestID)
		return m
	}
	return nil
}

func partial(t *testing.T, path string, expected, actual any) {
	t.Helper()
	switch e := expected.(type) {
	case map[string]any:
		a, ok := actual.(map[string]any)
		if !ok {
			t.Errorf("%s: expected object, got %#v", path, actual)
			return
		}
		for k, v := range e {
			partial(t, path+"."+k, v, a[k])
		}
	case []any:
		a, ok := actual.([]any)
		if !ok || len(a) != len(e) {
			t.Errorf("%s: expected %d items, got %#v", path, len(e), actual)
			return
		}
		for i := range e {
			partial(t, fmt.Sprintf("%s[%d]", path, i), e[i], a[i])
		}
	case nil:
		if actual != nil && actual != 0 && actual != float64(0) {
			t.Errorf("%s: expected null, got %#v", path, actual)
		}
	case float64:
		if fmt.Sprint(e) != fmt.Sprint(actual) {
			t.Errorf("%s: expected %v, got %#v", path, e, actual)
		}
	default:
		if !reflect.DeepEqual(e, actual) {
			t.Errorf("%s: expected %#v, got %#v", path, e, actual)
		}
	}
}

func TestConformance(t *testing.T) {
	raw, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var f fixtureFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.Cases {
		c := c
		t.Run(c["name"].(string), func(t *testing.T) {
			if c["dynamic_only"] == true {
				t.Skip("input cannot be expressed with Go types")
			}
			t.Setenv("PUSHIMO_API_KEY", "")
			responses, _ := c["responses"].([]any)
			rt := &mockRT{}
			for _, r := range responses {
				rt.responses = append(rt.responses, r.(map[string]any))
			}
			var sleeps []float64
			cc, _ := c["client"].(map[string]any)
			key := f.APIKey
			if k, ok := cc["api_key"].(string); ok {
				key = k
			}
			opts := []Option{WithHTTPClient(&http.Client{Transport: rt}), WithTimeout(50 * time.Millisecond)}
			if s, ok := cc["source"].(string); ok {
				opts = append(opts, WithSource(s))
			}
			if s, ok := cc["base_url"].(string); ok {
				opts = append(opts, WithBaseURL(s))
			}
			if n, ok := cc["max_retries"].(float64); ok {
				opts = append(opts, WithMaxRetries(int(n)))
			}

			var result any
			client, err := NewClient(key, opts...)
			if err == nil {
				client.sleep = func(_ context.Context, d time.Duration) error { sleeps = append(sleeps, d.Seconds()); return nil }
				ctx := context.Background()
				switch c["operation"] {
				case "send":
					p := c["params"].(map[string]any)
					n := &Notification{}
					n.Source, _ = p["source"].(string)
					n.Title, _ = p["title"].(string)
					n.Message, _ = p["message"].(string)
					pr, _ := p["priority"].(string)
					n.Priority = Priority(pr)
					n.URL, _ = p["url"].(string)
					n.ImageURL, _ = p["image_url"].(string)
					n.DedupeKey, _ = p["dedupe_key"].(string)
					if m, ok := p["metadata"].(map[string]any); ok {
						n.Metadata = map[string]string{}
						for k, v := range m {
							n.Metadata[k] = v.(string)
						}
					}
					if d, ok := p["devices"].([]any); ok {
						for _, x := range d {
							n.Devices = append(n.Devices, x.(string))
						}
					}
					var sopts []SendOption
					if o, ok := c["options"].(map[string]any); ok {
						sopts = append(sopts, WithIdempotencyKey(o["idempotency_key"].(string)))
					}
					result, err = client.Send(ctx, n, sopts...)
				case "account":
					result, err = client.Account(ctx)
				case "usage":
					result, err = client.Usage(ctx)
				}
			}

			if exp, ok := c["expect_error"].(map[string]any); ok {
				var pe *Error
				if !errors.As(err, &pe) {
					t.Fatalf("expected *Error, got %v", err)
				}
				partial(t, "error", exp, map[string]any{
					"type": string(pe.Type), "code": pe.Code, "http_status": nz(pe.HTTPStatus), "field": nz(pe.Field),
					"retry_after": nz(pe.RetryAfter), "request_id": nz(pe.RequestID), "message": pe.Message, "quota": canonQuota(pe.Quota),
				})
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if exp, ok := c["expect_result"]; ok {
				b, _ := json.Marshal(canonical(result))
				var actual any
				_ = json.Unmarshal(b, &actual)
				partial(t, "result", exp, actual)
			}
			if n, ok := c["expect_attempts"].(float64); ok && len(rt.calls) != int(n) {
				t.Errorf("attempts: expected %v, got %d", n, len(rt.calls))
			}
			if s, ok := c["expect_sleeps"].([]any); ok {
				if len(s) != len(sleeps) {
					t.Errorf("sleeps: expected %v, got %v", s, sleeps)
				}
				for i := range s {
					if i < len(sleeps) && s[i].(float64) != sleeps[i] {
						t.Errorf("sleeps: expected %v, got %v", s, sleeps)
					}
				}
			}
			exp, _ := c["expect_request"].(map[string]any)
			keys := map[string]bool{}
			for _, call := range rt.calls {
				r := call.req
				keys[r.Header.Get("Idempotency-Key")] = true
				if m, ok := exp["method"].(string); ok && r.Method != m {
					t.Errorf("method %s", r.Method)
				}
				if p, ok := exp["path"].(string); ok && (r.URL.Path != p || !strings.HasPrefix(r.URL.String(), "https://api.pushimo.com/")) {
					t.Errorf("url %s", r.URL)
				}
				if u, ok := exp["url"].(string); ok && r.URL.String() != u {
					t.Errorf("url %s", r.URL)
				}
				hs, _ := exp["headers"].(map[string]any)
				for name, v := range hs {
					actual := r.Header.Get(name)
					switch v {
					case "{{uuid}}":
						if !uuid4Re.MatchString(actual) {
							t.Errorf("header %s = %q is not a UUID v4", name, actual)
						}
					case "{{client}}":
						if !regexp.MustCompile(`^pushimo-go/\d+\.\d+\.\d+`).MatchString(actual) {
							t.Errorf("header %s = %q", name, actual)
						}
					default:
						if actual != v {
							t.Errorf("header %s = %q, want %q", name, actual, v)
						}
					}
				}
				absent, _ := exp["headers_absent"].([]any)
				for _, name := range absent {
					if r.Header.Get(name.(string)) != "" {
						t.Errorf("header %s must be absent", name)
					}
				}
				if want, ok := exp["body"]; ok {
					var got any
					if err := json.Unmarshal(call.body, &got); err != nil || !reflect.DeepEqual(got, want) {
						t.Errorf("body = %s, want %v", call.body, want)
					}
				}
			}
			if c["expect_same_idempotency_key"] == true && len(keys) != 1 {
				t.Errorf("Idempotency-Key changed between attempts: %v", keys)
			}
		})
	}
}
