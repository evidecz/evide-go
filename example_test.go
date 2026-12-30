package evide_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"time"

	evide "github.com/evidecz/evide-go"
	"github.com/evidecz/evide-go/webhook"
)

// fakeEvide stands in for https://api.evide.cz in the examples.
func fakeEvide() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/eet/sales":
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"id":"723411443412976000","status":"confirmed","pok":"a1b2c3d4-0000-4000-8000-000000000001-ff","kind":"sale","source":"api","register":"POKLADNA1","premisesId":11,"receiptNumber":"12345","total":105000,"warnings":[]}`)
		case "/api/v1/eet/sales/by-key/pos1:receipt:404":
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"status":404,"title":"Not Found","code":"EET_SALE_NOT_FOUND"}`)
		case "/api/v1/documents":
			if r.URL.Query().Get("cursor") == "" {
				_, _ = io.WriteString(w, `{"nextCursor":"p2","documents":[{"id":"1","number":"2027010001"},{"id":"2","number":"2027010002"}]}`)
				return
			}
			_, _ = io.WriteString(w, `{"documents":[{"id":"3","number":"2027010003"}]}`)
		}
	}))
}

// Record an EET sale. The idempotency key names the receipt, so a retry
// (by the client or by your outbox) never records it twice.
func ExampleClient_RecordEETSale() {
	srv := fakeEvide()
	defer srv.Close()
	c, err := evide.NewClient(srv.URL, "ak_test_example") // https://api.evide.cz in production
	if err != nil {
		log.Fatal(err)
	}
	total := int64(105000) // 1 050 Kč in haléře
	sale, created, err := c.RecordEETSale(context.Background(), evide.RecordEETSale{
		IdempotencyKey: "pos1:receipt:12345",
		Register:       "POKLADNA1",
		ReceiptNumber:  "12345",
		SoldAt:         time.Now(),
		Total:          &total,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(created, sale.Status, sale.ReceiptNumber)
	// Output: true confirmed 12345
}

// After a lost answer, look the sale up by its key: 404 means it never
// arrived, so post it again with the same key.
func ExampleClient_GetEETSaleByKey() {
	srv := fakeEvide()
	defer srv.Close()
	c, _ := evide.NewClient(srv.URL, "ak_test_example")
	_, err := c.GetEETSaleByKey(context.Background(), "pos1:receipt:404")
	switch {
	case evide.HasCode(err, "EET_SALE_NOT_FOUND"):
		fmt.Println("not there: post it again with the same key")
	case evide.IsRetryable(err):
		fmt.Println("try again later")
	case err != nil:
		fmt.Println("final:", err)
	}
	// Output: not there: post it again with the same key
}

// Your own Idempotency-Key makes a retry of a whole job safe too, for the
// POSTs that have no business key of their own.
func ExampleIdempotencyKey() {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Println("Idempotency-Key:", r.Header.Get("Idempotency-Key"))
		_, _ = io.WriteString(w, `{"id":"9","status":"cancelled"}`)
	}))
	defer srv.Close()
	c, _ := evide.NewClient(srv.URL, "ak_test_example")
	_, _ = c.CancelPaymentRequest(context.Background(), "9", evide.CancelPaymentRequest{}, evide.IdempotencyKey("job-42:cancel"))
	// Output: Idempotency-Key: job-42:cancel
}

// Iterate over every document; the iterator follows the cursors.
func ExampleClient_Documents() {
	srv := fakeEvide()
	defer srv.Close()
	c, _ := evide.NewClient(srv.URL, "ak_test_example")
	for doc, err := range c.Documents(context.Background(), evide.ListParams{Limit: 2}) {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(doc.Number)
	}
	// Output:
	// 2027010001
	// 2027010002
	// 2027010003
}

// Verify a webhook delivery before trusting it, then decode its data.
func Example_webhookVerification() {
	const secret = "whsec_MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=" // the endpoint's secret
	verifier, err := webhook.NewVerifier(secret)
	if err != nil {
		log.Fatal(err)
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20)) // the raw body, exactly as sent
		ev, err := verifier.Verify(r.Header, body)
		if err != nil {
			http.Error(w, "bad signature", http.StatusUnauthorized)
			return
		}
		if ev.Type == evide.EventEETSaleConfirmed {
			sale, err := webhook.DecodeAs[evide.EETSaleEvent](ev)
			if err == nil {
				fmt.Println("confirmed:", sale.Sale.ID)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	})

	// What Evide sends (signed here with the same secret, for the example).
	body := []byte(`{"id":"evt_1","type":"eet.sale.confirmed","version":1,"occurredAt":"2027-01-15T10:00:00Z","orgId":"1","data":{"sale":{"id":"723411443412976000","status":"confirmed"}}}`)
	req := httptest.NewRequest(http.MethodPost, "/webhooks/evide", nil)
	now := time.Now()
	req.Header.Set(webhook.HeaderID, "msg_1")
	req.Header.Set(webhook.HeaderTimestamp, fmt.Sprint(now.Unix()))
	req.Header.Set(webhook.HeaderSignature, verifier.Sign("msg_1", now, body))
	req.Body = io.NopCloser(bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	fmt.Println(rec.Code)
	// Output:
	// confirmed: 723411443412976000
	// 204
}
