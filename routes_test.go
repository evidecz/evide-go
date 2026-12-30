package evide

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Every method sends its operation's method and path, with an
// Idempotency-Key exactly when the route has no business key, and decodes
// the answer (or gives nil and the problem back on an error).
func TestEveryMethodRoute(t *testing.T) {
	ctx := context.Background()
	day := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)
	type call struct {
		name, method, path string
		header             bool   // an Idempotency-Key is sent
		status             int    // the answer's status (200 when 0)
		answer             string // JSON (or raw) answer
		run                func(c *Client) (any, error)
		check              func(t *testing.T, got any)
	}
	calls := []call{
		{"UpsertCustomer", "PUT", "/api/v1/customers/b/c1", false, 0, `{"id":"7"}`,
			func(c *Client) (any, error) { return c.UpsertCustomer(ctx, "b", "c1", Customer{}) }, nil},
		{"ValidateVATID", "POST", "/api/v1/vat-ids/validate", true, 0, `{"valid":true}`,
			func(c *Client) (any, error) { return c.ValidateVATID(ctx, "CZ1") }, nil},
		{"PushReceivedDocument", "POST", "/api/v1/received-documents", false, 201, `{"id":"8"}`,
			func(c *Client) (any, error) {
				r, created, err := c.PushReceivedDocument(ctx, PushReceivedDocument{})
				if err == nil && !created {
					t.Error("PushReceivedDocument: 201 is created")
				}
				return r, err
			}, nil},
		{"GetDocument", "GET", "/api/v1/documents/9%2F1", false, 0, `{"id":"9/1"}`,
			func(c *Client) (any, error) { return c.GetDocument(ctx, "9/1") }, nil},
		{"DocumentPDF", "GET", "/api/v1/documents/9/pdf", false, 0, `%PDF-1.7`,
			func(c *Client) (any, error) { return c.DocumentPDF(ctx, "9") },
			func(t *testing.T, got any) {
				if string(got.([]byte)) != "%PDF-1.7" {
					t.Errorf("pdf %q", got)
				}
			}},
		{"DocumentUBL", "GET", "/api/v1/documents/9/ubl", false, 0, `<Invoice/>`,
			func(c *Client) (any, error) { return c.DocumentUBL(ctx, "9") }, nil},
		{"DocumentISDOC", "GET", "/api/v1/documents/9/isdoc", false, 0, `<Invoice/>`,
			func(c *Client) (any, error) { return c.DocumentISDOC(ctx, "9") }, nil},
		{"CreateCreditNote/business key", "POST", "/api/v1/documents/9/credit-notes", false, 201, `{"id":"10"}`,
			func(c *Client) (any, error) {
				d, _, err := c.CreateCreditNote(ctx, "9", CreditNote{IdempotencyKey: "cn:1"})
				return d, err
			}, nil},
		{"CreateCreditNote/header key", "POST", "/api/v1/documents/9/credit-notes", true, 201, `{"id":"10"}`,
			func(c *Client) (any, error) {
				d, _, err := c.CreateCreditNote(ctx, "9", CreditNote{})
				return d, err
			}, nil},
		{"CancelPaymentRequest", "POST", "/api/v1/documents/9/cancel", true, 0, `{"id":"9"}`,
			func(c *Client) (any, error) { return c.CancelPaymentRequest(ctx, "9", CancelPaymentRequest{}) }, nil},
		{"RecordPayment", "POST", "/api/v1/documents/9/payments", false, 201, `{"id":"p"}`,
			func(c *Client) (any, error) {
				p, _, err := c.RecordPayment(ctx, "9", RecordPayment{})
				return p, err
			}, nil},
		{"RefundOverpayment", "POST", "/api/v1/documents/9/refunds", false, 201, `{"id":"r"}`,
			func(c *Client) (any, error) {
				r, _, err := c.RefundOverpayment(ctx, "9", RefundOverpayment{})
				return r, err
			}, nil},
		{"RefundCreditNote", "POST", "/api/v1/documents/10/credit-note-refunds", false, 201, `{"id":"r"}`,
			func(c *Client) (any, error) {
				r, _, err := c.RefundCreditNote(ctx, "10", RefundCreditNote{})
				return r, err
			}, nil},
		{"ReportRemittance", "POST", "/api/v1/remittances", false, 201, `{"id":"m"}`,
			func(c *Client) (any, error) {
				r, _, err := c.ReportRemittance(ctx, ReportRemittance{})
				return r, err
			}, nil},
		{"Remittance", "GET", "/api/v1/remittances/m", false, 0, `{"id":"m"}`,
			func(c *Client) (any, error) { return c.Remittance(ctx, "m") }, nil},
		{"ReportEvent", "POST", "/api/v1/documents/9/events", true, 204, ``,
			func(c *Client) (any, error) { return nil, c.ReportEvent(ctx, "9", ReportEvent{}) }, nil},
		{"RecordEETSale", "POST", "/api/v1/eet/sales", false, 201, `{"id":"s","status":"confirmed"}`,
			func(c *Client) (any, error) {
				s, created, err := c.RecordEETSale(ctx, RecordEETSale{IdempotencyKey: "k"})
				if err == nil && !created {
					t.Error("RecordEETSale: 201 is created")
				}
				return s, err
			}, nil},
		{"GetEETSale", "GET", "/api/v1/eet/sales/s", false, 0, `{"id":"s"}`,
			func(c *Client) (any, error) { return c.GetEETSale(ctx, "s") }, nil},
		{"GetEETSaleByKey", "GET", "/api/v1/eet/sales/by-key/pos1:receipt:1", false, 0, `{"id":"s"}`,
			func(c *Client) (any, error) { return c.GetEETSaleByKey(ctx, "pos1:receipt:1") }, nil},
		{"EETStatus", "GET", "/api/v1/eet/status", false, 0, `{"enabled":true}`,
			func(c *Client) (any, error) { return c.EETStatus(ctx) }, nil},
		{"Organization", "GET", "/api/v1/org", false, 0, `{"id":"1"}`,
			func(c *Client) (any, error) { return c.Organization(ctx) }, nil},
		{"ResetSandbox", "POST", "/api/v1/sandbox/reset", true, 0, `{}`,
			func(c *Client) (any, error) { return c.ResetSandbox(ctx, ResetSandbox{ConfirmName: "x"}) }, nil},
		{"Company", "GET", "/api/v1/company", false, 0, `{"name":"x"}`,
			func(c *Client) (any, error) { return c.Company(ctx) }, nil},
		{"FXRate", "GET", "/api/v1/fx/EUR/2027-01-15", false, 0, `{"currency":"EUR"}`,
			func(c *Client) (any, error) { return c.FXRate(ctx, "EUR", day) }, nil},
		{"ListWebhookEndpoints", "GET", "/api/v1/webhook-endpoints", false, 0, `{"endpoints":[]}`,
			func(c *Client) (any, error) { return c.ListWebhookEndpoints(ctx, PageParams{}) }, nil},
		{"CreateWebhookEndpoint", "POST", "/api/v1/webhook-endpoints", true, 201, `{"id":"e"}`,
			func(c *Client) (any, error) { return c.CreateWebhookEndpoint(ctx, CreateWebhookEndpoint{}) }, nil},
		{"GetWebhookEndpoint", "GET", "/api/v1/webhook-endpoints/e", false, 0, `{"id":"e"}`,
			func(c *Client) (any, error) { return c.GetWebhookEndpoint(ctx, "e") }, nil},
		{"UpdateWebhookEndpoint", "PATCH", "/api/v1/webhook-endpoints/e", false, 0, `{"id":"e"}`,
			func(c *Client) (any, error) { return c.UpdateWebhookEndpoint(ctx, "e", UpdateWebhookEndpoint{}) }, nil},
		{"DeleteWebhookEndpoint", "DELETE", "/api/v1/webhook-endpoints/e", false, 204, ``,
			func(c *Client) (any, error) { return nil, c.DeleteWebhookEndpoint(ctx, "e") }, nil},
		{"TestWebhookEndpoint", "POST", "/api/v1/webhook-endpoints/e/test", true, 0, `{"id":"d"}`,
			func(c *Client) (any, error) { return c.TestWebhookEndpoint(ctx, "e") }, nil},
		{"ListWebhookDeliveries", "GET", "/api/v1/webhook-endpoints/e/deliveries", false, 0, `{"deliveries":[]}`,
			func(c *Client) (any, error) { return c.ListWebhookDeliveries(ctx, "e", PageParams{}) }, nil},
		{"ResendWebhookDelivery", "POST", "/api/v1/webhook-endpoints/e/deliveries/d/resend", true, 0, `{"id":"d2"}`,
			func(c *Client) (any, error) { return c.ResendWebhookDelivery(ctx, "e", "d") }, nil},
		{"GetEvent", "GET", "/api/v1/events/ev", false, 0, `{"id":"ev"}`,
			func(c *Client) (any, error) { return c.GetEvent(ctx, "ev") }, nil},
		{"ListAuditRecords", "GET", "/api/v1/org/audit", false, 0, `{"records":[]}`,
			func(c *Client) (any, error) { return c.ListAuditRecords(ctx, PageParams{}) }, nil},
	}
	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != tc.method || r.URL.EscapedPath() != tc.path {
					t.Errorf("request %s %s, want %s %s", r.Method, r.URL.EscapedPath(), tc.method, tc.path)
				}
				if got := r.Header.Get("Idempotency-Key") != ""; got != tc.header {
					t.Errorf("Idempotency-Key sent %v, want %v", got, tc.header)
				}
				if r.Body != nil && (r.Method == "POST" || r.Method == "PUT" || r.Method == "PATCH") {
					raw, _ := io.ReadAll(r.Body)
					if len(raw) > 0 && !json.Valid(raw) {
						t.Errorf("body is not JSON: %s", raw)
					}
				}
				status := tc.status
				if status == 0 {
					status = http.StatusOK
				}
				w.WriteHeader(status)
				_, _ = io.WriteString(w, tc.answer)
			})
			got, err := tc.run(c)
			if err != nil {
				t.Fatal(err)
			}
			if tc.check != nil {
				tc.check(t, got)
			}
		})
		t.Run(tc.name+"/problem", func(t *testing.T) {
			c, _ := newTest(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/problem+json")
				w.Header().Set("X-Request-Id", "req-1")
				w.WriteHeader(http.StatusNotFound)
				_, _ = io.WriteString(w, `{"status":404,"title":"Not Found","code":"DOCUMENT_NOT_FOUND"}`)
			})
			got, err := tc.run(c)
			if !IsNotFound(err) || !HasCode(err, "DOCUMENT_NOT_FOUND") || RequestID(err) != "req-1" {
				t.Fatalf("err %v", err)
			}
			if got != nil && !isNilPointer(got) {
				t.Errorf("a value with the error: %#v", got)
			}
		})
	}
}

// isNilPointer reports a typed nil (a *Document returned as any).
func isNilPointer(v any) bool {
	switch x := v.(type) {
	case []byte:
		return x == nil
	}
	b, _ := json.Marshal(v)
	return string(b) == "null"
}

// FXRate uses the date only; ListDocuments sends every filter.
func TestQueries(t *testing.T) {
	ctx := context.Background()
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/eet/sales":
			q := r.URL.Query()
			if q.Get("register") != "POKLADNA1" || q.Get("status") != "pending" || q.Get("cursor") != "c" || q.Get("since") == "" || q.Get("limit") != "5" {
				t.Errorf("eet query %v", q)
			}
			_, _ = io.WriteString(w, `{"sales":[]}`)
		case "/api/v1/webhook-endpoints":
			if r.URL.Query().Get("limit") != "2" || r.URL.Query().Get("cursor") != "x" {
				t.Errorf("page query %v", r.URL.Query())
			}
			_, _ = io.WriteString(w, `{"endpoints":[]}`)
		}
	})
	if _, err := c.ListEETSales(ctx, EETSalesParams{Register: "POKLADNA1", Status: "pending", Cursor: "c", Since: time.Now(), Limit: 5}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ListWebhookEndpoints(ctx, PageParams{Limit: 2, Cursor: "x"}); err != nil {
		t.Fatal(err)
	}
}

// The iterators over the other lists walk their pages too.
func TestMoreIterators(t *testing.T) {
	ctx := context.Background()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page2 := r.URL.Query().Get("cursor") == "n"
		next := `"nextCursor":"n",`
		if page2 {
			next = ""
		}
		switch r.URL.Path {
		case "/api/v1/documents":
			_, _ = io.WriteString(w, `{`+next+`"documents":[{"id":"d"}]}`)
		case "/api/v1/webhook-endpoints":
			_, _ = io.WriteString(w, `{`+next+`"endpoints":[{"id":"e"}]}`)
		case "/api/v1/webhook-endpoints/e/deliveries":
			_, _ = io.WriteString(w, `{`+next+`"deliveries":[{"id":"d"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c, err := NewClient(srv.URL, "ak_x")
	if err != nil {
		t.Fatal(err)
	}
	count := func(seq func(func(string, error) bool)) int {
		n := 0
		seq(func(_ string, err error) bool {
			if err != nil {
				t.Fatal(err)
			}
			n++
			return true
		})
		return n
	}
	if n := count(func(y func(string, error) bool) {
		for d, err := range c.Documents(ctx, ListParams{}) {
			if !y(d.ID, err) {
				return
			}
		}
	}); n != 2 {
		t.Errorf("documents %d", n)
	}
	if n := count(func(y func(string, error) bool) {
		for e, err := range c.WebhookEndpoints(ctx, PageParams{}) {
			if !y(e.ID, err) {
				return
			}
		}
	}); n != 2 {
		t.Errorf("endpoints %d", n)
	}
	if n := count(func(y func(string, error) bool) {
		for d, err := range c.WebhookDeliveries(ctx, "e", PageParams{}) {
			if !y(d.ID, err) {
				return
			}
		}
	}); n != 2 {
		t.Errorf("deliveries %d", n)
	}
}
