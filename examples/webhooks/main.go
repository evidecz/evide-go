// Command webhooks receives Evide's signed events with net/http.
//
//	EVIDE_WEBHOOK_SECRET=whsec_… go run ./examples/webhooks
//
// Point a webhook endpoint (Evide › Nastavení › Webhooky, or
// CreateWebhookEndpoint) at http(s)://<host>:8080/webhooks/evide.
package main

import (
	"io"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	evide "github.com/evidecz/evide-go"
	"github.com/evidecz/evide-go/webhook"
)

func main() {
	verifier, err := webhook.NewVerifier(os.Getenv("EVIDE_WEBHOOK_SECRET"))
	if err != nil {
		log.Fatal(err)
	}
	// Evide retries a delivery that was not answered 2xx, so an event may
	// arrive twice: remember the ids handled (a database table in real use).
	var seen sync.Map

	http.HandleFunc("POST /webhooks/evide", func(w http.ResponseWriter, r *http.Request) {
		// Verify the raw body exactly as sent, before any JSON parsing.
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "read", http.StatusBadRequest)
			return
		}
		ev, err := verifier.Verify(r.Header, body)
		if err != nil {
			http.Error(w, "bad signature", http.StatusUnauthorized)
			return
		}
		if _, dup := seen.LoadOrStore(ev.ID, true); dup {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		switch ev.Type {
		case evide.EventEETSaleConfirmed:
			sale, err := webhook.DecodeAs[evide.EETSaleEvent](ev)
			if err == nil {
				log.Printf("EET sale %s confirmed", sale.Sale.ID)
			}
		case evide.EventDocumentPaid:
			paid, err := webhook.DecodeAs[evide.PaymentEvent](ev)
			if err == nil {
				log.Printf("document %s paid", paid.Document.Number)
			}
		default:
			log.Printf("event %s (%s)", ev.ID, ev.Type)
		}
		w.WriteHeader(http.StatusNoContent) // answer quickly; do slow work later
	})
	srv := &http.Server{Addr: ":8080", ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
