package evide

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// An error answer carries its X-Request-Id, besides the body's traceId.
func TestProblemCarriesRequestID(t *testing.T) {
	c, _ := newTest(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Request-Id", "req-42")
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"title":"Not Found","status":404,"code":"DOCUMENT_NOT_FOUND","traceId":"first-1"}`))
	})
	_, err := c.GetDocument(context.Background(), "1")
	p, ok := AsProblem(err)
	if !ok || p.RequestID != "req-42" || p.TraceID != "first-1" || RequestID(err) != "req-42" {
		t.Fatalf("problem %+v", p)
	}
	if !strings.Contains(err.Error(), "request req-42") {
		t.Errorf("message %q", err.Error())
	}
	// A proxy's page keeps its status and the id too.
	c, _ = newTest(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Request-Id", "req-43")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("<html>no</html>"))
	})
	_, err = c.GetDocument(context.Background(), "1")
	if RequestID(err) != "req-43" || !hasStatus(err, http.StatusForbidden) {
		t.Fatalf("err %v", err)
	}
	if RequestID(errors.New("net")) != "" {
		t.Error("a request id from a non-problem")
	}
}

// The POSTs without a business key (x-idempotency kind header) send an
// Idempotency-Key of their own, the same on every retry; the caller's key
// wins; the business-key routes send none.
func TestAutomaticIdempotencyKey(t *testing.T) {
	var mu sync.Mutex
	keys := map[string][]string{}
	var calls atomic.Int32
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		keys[r.URL.Path] = append(keys[r.URL.Path], r.Header.Get("Idempotency-Key"))
		mu.Unlock()
		if r.URL.Path == "/api/v1/vat-ids/validate" && calls.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	ctx := context.Background()
	if _, err := c.ValidateVATID(ctx, "CZ01234561"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CancelPaymentRequest(ctx, "9", CancelPaymentRequest{}, IdempotencyKey("job-7")); err != nil {
		t.Fatal(err)
	}
	if err := c.ReportEvent(ctx, "9", ReportEvent{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.CreateCreditNote(ctx, "9", CreditNote{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.CreateCreditNote(ctx, "8", CreditNote{IdempotencyKey: "refund:1"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.RecordEETSale(ctx, RecordEETSale{IdempotencyKey: "s:1"}); err != nil {
		t.Fatal(err)
	}
	v := keys["/api/v1/vat-ids/validate"]
	if len(v) != 2 || len(v[0]) != 32 || v[0] != v[1] {
		t.Errorf("validate keys %q: want one made-up key, the same on the retry", v)
	}
	if k := keys["/api/v1/documents/9/cancel"]; len(k) != 1 || k[0] != "job-7" {
		t.Errorf("cancel keys %q", k)
	}
	if k := keys["/api/v1/documents/9/events"]; len(k) != 1 || len(k[0]) != 32 {
		t.Errorf("report event keys %q", k)
	}
	if k := keys["/api/v1/documents/9/credit-notes"]; len(k) != 1 || len(k[0]) != 32 {
		t.Errorf("credit note without a body key: %q", k)
	}
	if k := keys["/api/v1/documents/8/credit-notes"]; len(k) != 1 || k[0] != "" {
		t.Errorf("credit note with a body key: %q", k)
	}
	if k := keys["/api/v1/eet/sales"]; len(k) != 1 || k[0] != "" {
		t.Errorf("eet sale: %q", k)
	}
}

// Every request names the SDK.
func TestSDKHeaders(t *testing.T) {
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Office-SDK") != "go/"+Version || !strings.HasPrefix(r.Header.Get("User-Agent"), "evide-sdk-go/") {
			t.Errorf("headers %v", r.Header)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	if _, err := c.Organization(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// The iterators follow nextCursor to the last page, keep the filters, and
// stop fetching when the loop breaks or a page fails.
func TestIterators(t *testing.T) {
	var calls atomic.Int32
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		q := r.URL.Query()
		if q.Get("register") != "P1" || q.Get("limit") != "2" {
			t.Errorf("query %s", r.URL.RawQuery)
		}
		page := map[string]any{}
		switch q.Get("cursor") {
		case "":
			page = map[string]any{"sales": []map[string]string{{"id": "5"}, {"id": "4"}}, "nextCursor": "c1"}
		case "c1":
			page = map[string]any{"sales": []map[string]string{{"id": "3"}, {"id": "2"}}, "nextCursor": "c2"}
		case "c2":
			page = map[string]any{"sales": []map[string]string{{"id": "1"}}}
		case "bad":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"status":400,"code":"INVALID_CURSOR"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(page)
	})
	ctx := context.Background()
	var ids []string
	for s, err := range c.EETSales(ctx, EETSalesParams{Register: "P1", Limit: 2}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, s.ID)
	}
	if fmt.Sprint(ids) != "[5 4 3 2 1]" || calls.Load() != 3 {
		t.Fatalf("ids %v calls %d", ids, calls.Load())
	}
	calls.Store(0)
	for s := range c.EETSales(ctx, EETSalesParams{Register: "P1", Limit: 2}) {
		if s.ID == "4" {
			break
		}
	}
	if calls.Load() != 1 {
		t.Errorf("a break fetched on: %d calls", calls.Load())
	}
	var errs int
	for _, err := range c.EETSales(ctx, EETSalesParams{Register: "P1", Limit: 2, Cursor: "bad"}) {
		if !HasCode(err, "INVALID_CURSOR") {
			t.Errorf("err %v", err)
		}
		errs++
	}
	if errs != 1 {
		t.Errorf("errors yielded %d", errs)
	}
}

// Without Retry-After the waits grow and are jittered within [d/2, d].
func TestBackoffJitter(t *testing.T) {
	for attempt := range 5 {
		d := backoff(attempt)
		for range 50 {
			if j := equalJitter(d); j < d/2 || j > d {
				t.Fatalf("attempt %d: %v outside [%v, %v]", attempt, j, d/2, d)
			}
		}
	}
	if backoff(0) != 500*time.Millisecond || backoff(2) != 2*time.Second {
		t.Errorf("backoff %v %v", backoff(0), backoff(2))
	}
}

func TestSandbox(t *testing.T) {
	for key, want := range map[string]bool{"ak_test_abc": true, "ak_live": false} {
		c, err := NewClient("https://office.test", key)
		if err != nil || c.Sandbox() != want {
			t.Errorf("%s: %v %v", key, c.Sandbox(), err)
		}
	}
}

// A duplicate still running (409 IDEMPOTENCY_REQUEST_IN_PROGRESS) is
// retried after its Retry-After with the same key; another 409 is not.
func TestRetriesInProgress(t *testing.T) {
	var keys []string
	c, waits := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		if len(keys) == 1 {
			w.Header().Set("Retry-After", "2")
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"status":409,"code":"IDEMPOTENCY_REQUEST_IN_PROGRESS"}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})
	if _, err := c.ValidateVATID(context.Background(), "CZ01234561"); err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys[0] != keys[1] || len(*waits) != 1 || (*waits)[0] != 2*time.Second {
		t.Errorf("keys %q waits %v", keys, *waits)
	}
}

func TestAuditRecords(t *testing.T) {
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/org/audit" {
			t.Errorf("path %s", r.URL.Path)
		}
		if r.URL.Query().Get("cursor") == "" {
			_, _ = w.Write([]byte(`{"list":[{"id":"2","action":"members.added","actorType":"user","metadata":{}}],"nextCursor":"2"}`))
			return
		}
		_, _ = w.Write([]byte(`{"list":[{"id":"1","action":"apikeys.created","actorType":"user","metadata":{"name":"x"}}]}`))
	})
	var actions []string
	for rec, err := range c.AuditRecords(context.Background(), PageParams{}) {
		if err != nil {
			t.Fatal(err)
		}
		actions = append(actions, rec.Action)
	}
	if fmt.Sprint(actions) != "[members.added apikeys.created]" {
		t.Errorf("actions %v", actions)
	}
}

// A Retry-After longer than WithMaxWait ends the call; a DELETE is retried
// only when it cannot have reached Office; a raw POST gets a key, a fresh
// one per call.
func TestRetryPolicy(t *testing.T) {
	var calls atomic.Int32
	c, waits := newTest(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	if _, err := c.Organization(context.Background()); !hasStatus(err, 503) || calls.Load() != 1 || len(*waits) != 0 {
		t.Errorf("Retry-After above the cap: %v, %d calls, waits %v", err, calls.Load(), *waits)
	}

	var statuses []int
	c, _ = newTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method %s", r.Method)
		}
		code := http.StatusServiceUnavailable
		if r.URL.Path == "/api/v1/webhook-endpoints/429" && len(statuses) == 0 {
			code = http.StatusTooManyRequests
		} else if r.URL.Path == "/api/v1/webhook-endpoints/429" {
			code = http.StatusNoContent
		}
		statuses = append(statuses, code)
		w.WriteHeader(code)
	})
	if err := c.DeleteWebhookEndpoint(context.Background(), "503"); !hasStatus(err, 503) || len(statuses) != 1 {
		t.Errorf("a DELETE after a 503: %v %v", err, statuses)
	}
	statuses = nil
	if err := c.DeleteWebhookEndpoint(context.Background(), "429"); err != nil || len(statuses) != 2 {
		t.Errorf("a DELETE after a 429: %v %v", err, statuses)
	}

	var keys []string
	c, _ = newTest(t, func(w http.ResponseWriter, r *http.Request) {
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	var out map[string]bool
	for range 2 {
		if _, err := c.Request(context.Background(), http.MethodPost, "/future/route", nil, map[string]int{"a": 1}, &out); err != nil || !out["ok"] {
			t.Fatal(err)
		}
	}
	if _, err := c.Request(context.Background(), http.MethodGet, "future", nil, nil, &out); err != nil {
		t.Fatal(err)
	}
	if len(keys) != 3 || len(keys[0]) != 32 || keys[0] == keys[1] || keys[2] != "" {
		t.Errorf("raw keys %q", keys)
	}
}

// Nothing prints the API key; a plain-http base URL is refused unless
// local or allowed; an error comes with nil.
func TestSafety(t *testing.T) {
	c, err := NewClient("https://office.test", "ak_live_secret")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{fmt.Sprint(c), fmt.Sprintf("%v %+v %#v %s", c, c, c, c), fmt.Sprintf("%+v %#v", *c, *c)} {
		if strings.Contains(s, "ak_") {
			t.Errorf("the key leaks: %s", s)
		}
	}
	if _, err := NewClient("http://office.test", "ak_x"); err == nil {
		t.Error("plain http accepted")
	}
	if _, err := NewClient("http://office.test", "ak_x", WithInsecureHTTP()); err != nil {
		t.Error(err)
	}
	if _, err := NewClient("http://127.0.0.1:8080", "ak_x"); err != nil {
		t.Error(err)
	}
	c, _ = newTest(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	if doc, err := c.GetDocument(context.Background(), "1"); doc != nil || err == nil {
		t.Errorf("doc %v err %v", doc, err)
	}
}
