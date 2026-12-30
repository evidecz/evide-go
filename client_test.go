package evide

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func newTest(t *testing.T, h http.HandlerFunc) (*Client, *[]time.Duration) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := NewClient(srv.URL, "ak_test")
	if err != nil {
		t.Fatal(err)
	}
	var waits []time.Duration
	c.sleep = func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }
	c.jitter = func(d time.Duration) time.Duration { return d }
	c.retryAfterJitter = func(time.Duration) time.Duration { return 0 }
	return c, &waits
}

func TestRetriesHonourRetryAfter(t *testing.T) {
	var calls atomic.Int32
	c, waits := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ak_test" || r.URL.Path != "/api/v1/documents" {
			t.Errorf("request %s %s", r.Header.Get("Authorization"), r.URL.Path)
		}
		switch calls.Add(1) {
		case 1:
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusTooManyRequests)
		case 2:
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"9","number":"326110001"}`))
		}
	})
	doc, created, err := c.IssueDocument(context.Background(), IssueDocument{Brand: "b", IdempotencyKey: "k"})
	if err != nil || !created || doc.Number != "326110001" {
		t.Fatalf("doc %+v created %v err %v", doc, created, err)
	}
	if len(*waits) != 2 || (*waits)[0] != 7*time.Second || (*waits)[1] != time.Second {
		t.Errorf("waits %v", *waits)
	}
}

func TestProblemIsTheError(t *testing.T) {
	var calls atomic.Int32
	c, _ := newTest(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"title":"Conflict","status":409,"code":"DOCUMENT_NOT_CREDITABLE","detail":"cancelled"}`))
	})
	_, _, err := c.CreateCreditNote(context.Background(), "9", CreditNote{Reason: "x"})
	if !IsConflict(err) || !HasCode(err, "DOCUMENT_NOT_CREDITABLE") || IsNotFound(err) {
		t.Errorf("err %v", err)
	}
	if calls.Load() != 1 {
		t.Errorf("a 409 was retried: %d calls", calls.Load())
	}
}

func TestGivesUpAfterRetries(t *testing.T) {
	var calls atomic.Int32
	c, _ := newTest(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("<html>bad gateway</html>"))
	})
	_, err := c.GetDocument(context.Background(), "9")
	if p, ok := AsProblem(err); !ok || p.Status != http.StatusBadGateway {
		t.Errorf("err %v", err)
	}
	if calls.Load() != 4 {
		t.Errorf("calls %d, want 1 + 3 retries", calls.Load())
	}
}

func TestListQueryAndRawFiles(t *testing.T) {
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/documents":
			if q := r.URL.Query(); q.Get("externalRef") != "org_42" || q.Get("limit") != "10" || q.Has("brand") {
				t.Errorf("query %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"documents":[],"nextCursor":"c2"}`))
		case "/api/v1/documents/9/pdf":
			_, _ = w.Write([]byte("%PDF-1.7"))
		}
	})
	list, err := c.ListDocuments(context.Background(), ListParams{ExternalRef: "org_42", Limit: 10})
	if err != nil || list.NextCursor != "c2" {
		t.Fatalf("list %+v %v", list, err)
	}
	pdf, err := c.DocumentPDF(context.Background(), "9")
	if err != nil || string(pdf) != "%PDF-1.7" {
		t.Fatalf("pdf %q %v", pdf, err)
	}
}

// A returned payment is posted to /bank/returned-payments; a retry after a
// lost answer is the stored one (200, created false), another body under
// the ref is IDEMPOTENCY_KEY_REUSED.
func TestReportReturnedPayment(t *testing.T) {
	var calls atomic.Int32
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/bank/returned-payments" {
			t.Errorf("request %s %s", r.Method, r.URL.Path)
		}
		switch calls.Add(1) {
		case 1:
			w.WriteHeader(http.StatusServiceUnavailable)
		case 2:
			_, _ = w.Write([]byte(`{"id":"9","externalRef":"tiskarnik:return:1","status":"linked","incomingLinked":true,"outgoingLinked":true}`))
		default:
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"title":"Conflict","status":409,"code":"IDEMPOTENCY_KEY_REUSED"}`))
		}
	})
	in := ReportReturnedPayment{IncomingFioID: "28020222335", OutgoingFioID: "28020244494", AmountMinor: 25600,
		Currency: "CZK", ExternalRef: "tiskarnik:return:1"}
	rp, created, err := c.ReportReturnedPayment(context.Background(), in)
	if err != nil || created || rp.Status != ReturnedLinked || !rp.OutgoingLinked {
		t.Fatalf("returned %+v created %v err %v", rp, created, err)
	}
	in.Note = "jiná"
	if _, _, err := c.ReportReturnedPayment(context.Background(), in); !IsConflict(err) || !HasCode(err, "IDEMPOTENCY_KEY_REUSED") {
		t.Errorf("another body: %v", err)
	}
}
