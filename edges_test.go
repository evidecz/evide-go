package evide

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRetryAfterForms(t *testing.T) {
	future := time.Now().Add(90 * time.Second).UTC().Format(http.TimeFormat)
	past := time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat)
	for _, tc := range []struct {
		in   string
		want func(time.Duration) bool
	}{
		{"", func(d time.Duration) bool { return d == 0 }},
		{"7", func(d time.Duration) bool { return d == 7*time.Second }},
		{"-1", func(d time.Duration) bool { return d == 0 }},
		{"1.5", func(d time.Duration) bool { return d == 0 }},
		{"soon", func(d time.Duration) bool { return d == 0 }},
		{future, func(d time.Duration) bool { return d > 80*time.Second && d <= 90*time.Second }},
		{past, func(d time.Duration) bool { return d == 0 }},
	} {
		if got := retryAfter(tc.in); !tc.want(got) {
			t.Errorf("retryAfter(%q) = %v", tc.in, got)
		}
	}
}

// A Retry-After longer than WithMaxWait ends the call at once with the
// problem; no sleep.
func TestRetryAfterBeyondMaxWait(t *testing.T) {
	var calls atomic.Int32
	c, waits := newTest(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	_, err := c.Organization(context.Background())
	if calls.Load() != 1 || len(*waits) != 0 || !IsRetryable(err) {
		t.Fatalf("calls %d waits %v err %v", calls.Load(), *waits, err)
	}
}

// WithRetries(0): one attempt, the error back for the caller's outbox.
func TestNoRetries(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	c, _ := NewClient(srv.URL, "ak_x", WithRetries(0))
	_, _, err := c.RecordEETSale(context.Background(), RecordEETSale{IdempotencyKey: "k"})
	if calls.Load() != 1 || !IsRetryable(err) {
		t.Fatalf("calls %d err %v", calls.Load(), err)
	}
}

// A connection that never reached Evide is retried, a DELETE included.
func TestConnectionRefusedIsRetried(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close() // nothing listens there now
	c, err := NewClient("http://"+addr, "ak_x", WithRetries(2))
	if err != nil {
		t.Fatal(err)
	}
	var waits int
	c.sleep = func(context.Context, time.Duration) error { waits++; return nil }
	err = c.DeleteWebhookEndpoint(context.Background(), "e")
	if err == nil || waits != 2 || !IsRetryable(err) || !strings.HasPrefix(err.Error(), "evide: ") {
		t.Fatalf("waits %d err %v", waits, err)
	}
	if _, ok := AsProblem(err); ok {
		t.Error("a network error is no Problem")
	}
}

// A DELETE that reached Evide (503) is not retried: it may have run.
func TestDeleteNotRetriedAfterAnAnswer(t *testing.T) {
	var calls atomic.Int32
	c, _ := newTest(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	_ = c.DeleteWebhookEndpoint(context.Background(), "e")
	if calls.Load() != 1 {
		t.Fatalf("calls %d", calls.Load())
	}
}

// Cancelling the context stops the wait between retries.
func TestContextCancelStopsRetries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "5")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	c, _ := NewClient(srv.URL, "ak_x")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.Organization(ctx)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 3*time.Second {
		t.Fatalf("err %v after %v", err, time.Since(start))
	}
	cctx, ccancel := context.WithCancel(context.Background())
	ccancel()
	_, err = c.Organization(cctx)
	if !errors.Is(err, context.Canceled) || IsRetryable(err) {
		t.Fatalf("cancelled: %v (retryable %v)", err, IsRetryable(err))
	}
}

// WithTimeout bounds one attempt; the client's own http.Client is copied,
// never the caller's changed.
func TestWithTimeout(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(block)
	shared := &http.Client{}
	c, _ := NewClient(srv.URL, "ak_x", WithHTTPClient(shared), WithTimeout(50*time.Millisecond), WithRetries(0))
	if shared.Timeout != 0 {
		t.Error("WithTimeout changed the caller's http.Client")
	}
	_, err := c.Organization(context.Background())
	if err == nil || !IsRetryable(err) {
		t.Fatalf("err %v", err)
	}
}

// An error answer that is not a problem document keeps its status; one
// without a code has an empty Code.
func TestProblemParsing(t *testing.T) {
	for _, tc := range []struct {
		body, ctype string
		status      int
		code        string
	}{
		{"<html>Bad gateway</html>", "text/html", 502, ""},
		{"", "", 500, ""},
		{`{"title":"x"}`, "application/json", 400, ""},
		{`{"status":422,"title":"Unprocessable","code":"EET_REGISTER_UNKNOWN","detail":"POKLADNA9"}`, "application/problem+json", 422, "EET_REGISTER_UNKNOWN"},
	} {
		c, _ := newTest(t, func(w http.ResponseWriter, _ *http.Request) {
			if tc.ctype != "" {
				w.Header().Set("Content-Type", tc.ctype)
			}
			w.WriteHeader(tc.status)
			_, _ = io.WriteString(w, tc.body)
		})
		c.maxRetries = 0
		_, err := c.Organization(context.Background())
		p, ok := AsProblem(err)
		if !ok || p.Status != tc.status || p.Code != tc.code {
			t.Errorf("%q: problem %+v", tc.body, p)
			continue
		}
		if !strings.HasPrefix(err.Error(), "evide: ") {
			t.Errorf("message %q", err.Error())
		}
	}
}

func TestIsRetryable(t *testing.T) {
	prob := func(status int, code string) error { return &Problem{Status: status, Code: code} }
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{nil, false},
		{context.Canceled, false},
		{fmt.Errorf("wrapped: %w", context.Canceled), false},
		{errors.New("evide: dial tcp: connection refused"), true},
		{context.DeadlineExceeded, true},
		{prob(429, ""), true},
		{prob(500, ""), true},
		{prob(503, ""), true},
		{prob(409, "IDEMPOTENCY_REQUEST_IN_PROGRESS"), true},
		{prob(409, "IDEMPOTENCY_KEY_REUSED"), false},
		{prob(400, "VALIDATION_FAILED"), false},
		{prob(404, "EET_SALE_NOT_FOUND"), false},
		{fmt.Errorf("outbox: %w", prob(502, "")), true},
	} {
		if got := IsRetryable(tc.err); got != tc.want {
			t.Errorf("IsRetryable(%v) = %v", tc.err, got)
		}
	}
}

func TestNewClientFromEnv(t *testing.T) {
	t.Setenv("EVIDE_API_KEY", "")
	t.Setenv("EVIDE_BASE_URL", "")
	if _, err := NewClientFromEnv(); err == nil {
		t.Error("no key: want an error")
	}
	t.Setenv("EVIDE_API_KEY", "ak_test_abc")
	c, err := NewClientFromEnv()
	if err != nil || !strings.Contains(c.String(), DefaultBaseURL) || !c.Sandbox() {
		t.Fatalf("default: %v %v", c, err)
	}
	t.Setenv("EVIDE_BASE_URL", "http://localhost:8080")
	if c, err = NewClientFromEnv(); err != nil || !strings.Contains(c.String(), "localhost:8080") {
		t.Fatalf("base: %v %v", c, err)
	}
	t.Setenv("EVIDE_BASE_URL", "::bad")
	if _, err = NewClientFromEnv(); err == nil {
		t.Error("bad base URL: want an error")
	}
}

// The key never appears in any formatting of the client.
func TestClientNeverPrintsTheKey(t *testing.T) {
	c, _ := NewClient("https://api.evide.cz", "ak_live_supersecret")
	for _, f := range []string{"%v", "%+v", "%#v", "%s"} {
		if s := fmt.Sprintf(f, c); strings.Contains(s, "supersecret") || !strings.Contains(s, "evide.Client") {
			t.Errorf("%s: %s", f, s)
		}
		if s := fmt.Sprintf(f, *c); strings.Contains(s, "supersecret") {
			t.Errorf("%s (value): %s", f, s)
		}
	}
}

func TestJitterBounds(t *testing.T) {
	for range 200 {
		if d := equalJitter(2 * time.Second); d < time.Second || d > 2*time.Second {
			t.Fatalf("equalJitter %v", d)
		}
		if d := smallJitter(30 * time.Second); d < 0 || d >= time.Second {
			t.Fatalf("smallJitter %v", d)
		}
	}
	if smallJitter(0) != 0 || equalJitter(1) != 1 {
		t.Error("tiny durations")
	}
	if err := sleepCtx(context.Background(), time.Millisecond); err != nil {
		t.Error(err)
	}
}

func TestCompanyRegisteredOn(t *testing.T) {
	c := Company{VATRegistrations: []VATRegistration{{Kind: "payer", From: "2026-11-16"}, {Kind: "oss", From: "2026-01-01", To: "2026-06-30"}}}
	day := func(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d }
	if !c.RegisteredOn("payer", day("2027-01-01")) || c.RegisteredOn("payer", day("2026-11-15")) {
		t.Error("payer")
	}
	if !c.RegisteredOn("oss", day("2026-06-30")) || c.RegisteredOn("oss", day("2026-07-01")) {
		t.Error("oss")
	}
}

func TestReturnedPaymentNormalize(t *testing.T) {
	r := ReportReturnedPayment{Currency: " czk ", ExternalRef: " r1 ", Note: " n "}
	r.Normalize()
	if r.Currency != "CZK" || r.ExternalRef != "r1" || r.Note != "n" {
		t.Errorf("%+v", r)
	}
}

// WithMaxWait caps the wait between retries.
func TestWithMaxWait(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "3")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, `{"id":"1"}`)
	}))
	defer srv.Close()
	c, _ := NewClient(srv.URL, "ak_x", WithMaxWait(2*time.Second))
	if _, err := c.Organization(context.Background()); err == nil || calls.Load() != 1 {
		t.Fatalf("Retry-After 3 s over a 2 s cap: calls %d err %v", calls.Load(), err)
	}
}

// An answer that is not the expected JSON is an error, never a zero value.
func TestUndecodableAnswer(t *testing.T) {
	c, _ := newTest(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"id":`)
	})
	if doc, err := c.GetDocument(context.Background(), "1"); err == nil || doc != nil || !strings.Contains(err.Error(), "decode answer") {
		t.Fatalf("doc %v err %v", doc, err)
	}
}

// An iterator stops at the first error (yielding it once) and when the
// loop breaks, without fetching further pages.
func TestIteratorErrorAndEarlyStop(t *testing.T) {
	var calls atomic.Int32
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Query().Get("cursor") == "bad" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"status":400,"code":"INVALID_CURSOR"}`)
			return
		}
		_, _ = io.WriteString(w, `{"nextCursor":"bad","events":[{"id":"1"},{"id":"2"}]}`)
	})
	var ids []string
	var errs int
	for ev, err := range c.Events(context.Background(), EventsParams{}) {
		if err != nil {
			errs++
			if !HasCode(err, "INVALID_CURSOR") {
				t.Errorf("err %v", err)
			}
			continue
		}
		ids = append(ids, ev.ID)
	}
	if len(ids) != 2 || errs != 1 || calls.Load() != 2 {
		t.Fatalf("ids %v errs %d calls %d", ids, errs, calls.Load())
	}
	calls.Store(0)
	for range c.Events(context.Background(), EventsParams{}) {
		break
	}
	if calls.Load() != 1 {
		t.Errorf("early stop fetched %d pages", calls.Load())
	}
}
