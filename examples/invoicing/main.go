// Command invoicing issues an invoice, reports that it was paid, saves its
// PDF and lists the newest documents.
//
//	EVIDE_API_KEY=ak_test_… EVIDE_BRAND=<your brand key> go run ./examples/invoicing
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	evide "github.com/evidecz/evide-go"
)

func main() {
	c, err := evide.NewClientFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	brand := os.Getenv("EVIDE_BRAND")
	if brand == "" {
		log.Fatal("set EVIDE_BRAND to a brand key of your organization")
	}
	order := fmt.Sprintf("example-order-%d", time.Now().Unix())
	gross := true

	// The idempotency key is your id of what is billed: issuing again with
	// it returns the same document (created = false), never a second one.
	doc, created, err := c.IssueDocument(ctx, evide.IssueDocument{
		Brand:          brand,
		IdempotencyKey: order,
		Customer: &evide.Customer{
			Type: "b2b", Name: "Odběratel s.r.o.", Country: "CZ",
			Street: "Lupáčova 123/4", City: "Praha", PostalCode: "130 00",
		},
		Lines:            []evide.Line{{Name: "Tisk letáků A5", Quantity: "500", Unit: "piece", UnitPrice: "2.40"}},
		PricesIncludeVAT: &gross,
	})
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("invoice %s (created %v), payable %d %s", doc.Number, created, doc.PayableMinor, doc.Currency)

	// A payment, idempotent by your payment's id (ExternalRef).
	if _, _, err := c.RecordPayment(ctx, doc.ID, evide.RecordPayment{
		Method: "card", AmountMinor: doc.PayableMinor, Currency: doc.Currency,
		ExternalRef: order + ":payment",
	}); err != nil {
		log.Fatal(err)
	}

	pdf, err := c.DocumentPDF(ctx, doc.ID)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(doc.Number+".pdf", pdf, 0o600); err != nil {
		log.Fatal(err)
	}
	log.Printf("saved %s.pdf", doc.Number)

	// The iterator follows the cursors; breaking out stops fetching.
	n := 0
	for d, err := range c.Documents(ctx, evide.ListParams{Brand: brand, Limit: 20}) {
		if err != nil {
			log.Fatal(err)
		}
		log.Printf("%s %s %s", d.Number, d.Status, d.Currency)
		if n++; n == 10 {
			break
		}
	}
}
