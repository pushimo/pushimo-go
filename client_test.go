package pushimo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testKey = "pak_live_0123456789abcdefghijABCDEFGHIJ01"

func okHandler(t *testing.T, seen *[]*http.Request, bodies *[]string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*seen = append(*seen, r)
		*bodies = append(*bodies, string(b))
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Pushimo-Quota-Limit", "1000")
		w.Header().Set("X-Pushimo-Quota-Remaining", "999")
		w.Header().Set("X-Pushimo-Quota-Reset", "2026-12-01T00:00:00.000Z")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"data":{"id":"ntf_local","source_id":"src_local","status":"queued","deduplicated":false,"devices":1},"meta":{"request_id":"req_local"}}`))
	}
}

func TestSendOverHTTP(t *testing.T) {
	var seen []*http.Request
	var bodies []string
	srv := httptest.NewServer(okHandler(t, &seen, &bodies))
	defer srv.Close()
	c, err := NewClient(testKey, WithSource("Local"), WithBaseURL(strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)+"/v1"), WithAppInfo("my-app/2.1"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Send(context.Background(), &Notification{Title: "Café ✅ <b>", Message: "two\nlines", Priority: PriorityHigh})
	if err != nil {
		t.Fatal(err)
	}
	if res.ID != "ntf_local" || res.Devices != 1 || res.RequestID != "req_local" || res.Quota.Remaining != 999 || res.Quota.Reset.Day() != 1 {
		t.Fatalf("unexpected result %+v", res)
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(bodies[0]), &body)
	if body["title"] != "Café ✅ <b>" || body["priority"] != "high" || body["source"] != "Local" || !strings.Contains(bodies[0], "<b>") {
		t.Fatalf("body %s", bodies[0])
	}
	if seen[0].Header.Get("Authorization") != "Bearer "+testKey || !strings.HasSuffix(seen[0].Header.Get("X-Pushimo-Client"), " my-app/2.1") {
		t.Fatalf("headers %v", seen[0].Header)
	}
	if _, err := c.Send(context.Background(), &Notification{Title: "Again"}); err != nil {
		t.Fatal(err)
	}
	if seen[0].Header.Get("Idempotency-Key") == seen[1].Header.Get("Idempotency-Key") {
		t.Fatal("each Send needs its own Idempotency-Key")
	}
}

func TestEnvironmentKey(t *testing.T) {
	t.Setenv("PUSHIMO_API_KEY", testKey)
	c, err := NewClient("")
	if err != nil || c.apiKey != testKey {
		t.Fatalf("env key not used: %v", err)
	}
}

func TestKeyNeverPrinted(t *testing.T) {
	c, _ := NewClient(testKey)
	for _, s := range []string{fmt.Sprint(c), fmt.Sprintf("%v %+v %#v %s", c, c, c, c)} {
		if strings.Contains(s, testKey) {
			t.Fatalf("key leaked: %s", s)
		}
	}
}

func TestTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer srv.Close()
	c, _ := NewClient(testKey, WithBaseURL(srv.URL), WithTimeout(100*time.Millisecond), WithMaxRetries(0))
	_, err := c.Usage(context.Background())
	if !errors.Is(err, TimeoutError) || !errors.Is(err, ConnectionError) {
		t.Fatalf("want TimeoutError, got %v", err)
	}
}

func TestRedirectNotFollowed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://127.0.0.1:1/", http.StatusFound)
	}))
	defer srv.Close()
	c, _ := NewClient(testKey, WithBaseURL(srv.URL), WithMaxRetries(0))
	_, err := c.Usage(context.Background())
	var pe *Error
	if !errors.As(err, &pe) || pe.HTTPStatus != 302 || pe.Code != "http_302" {
		t.Fatalf("got %v", err)
	}
}

func TestConnectionRefused(t *testing.T) {
	c, _ := NewClient(testKey, WithBaseURL("http://127.0.0.1:1/v1/"), WithMaxRetries(0))
	_, err := c.Usage(context.Background())
	if !errors.Is(err, ConnectionError) || errors.Is(err, TimeoutError) {
		t.Fatalf("got %v", err)
	}
}

func TestCallerCancellationIsNotRetried(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		<-r.Context().Done()
	}))
	defer srv.Close()
	c, _ := NewClient(testKey, WithBaseURL(srv.URL))
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := c.Usage(ctx)
	if !errors.Is(err, context.DeadlineExceeded) || calls.Load() != 1 {
		t.Fatalf("got %v after %d calls", err, calls.Load())
	}
}

func TestInvalidUTF8RejectedLocally(t *testing.T) {
	c, _ := NewClient(testKey, WithSource("S"))
	_, err := c.Send(context.Background(), &Notification{Title: "bad \xc3\x28"})
	var pe *Error
	if !errors.As(err, &pe) || pe.Type != ValidationError || pe.Field != "title" {
		t.Fatalf("got %v", err)
	}
}
