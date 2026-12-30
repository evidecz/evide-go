// Command eet-pos records EET 2.0 sales the way a till should: every
// receipt goes into an outbox with a stable idempotency key, and the
// outbox (not the SDK) decides when to try again.
//
//	EVIDE_API_KEY=ak_test_… go run ./examples/eet-pos
//
// A sandbox organization has the register SANDBOX, numbered by Evide.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	evide "github.com/evidecz/evide-go"
)

// outboxRow is what a till stores with each receipt, in the same database
// transaction as the receipt itself.
type outboxRow struct {
	Key    string // stable: names the receipt, never a random value per attempt
	SoldAt time.Time
	Total  int64 // haléře; negative for a storno
	Storno string
}

func main() {
	// Retries off: a till keeps selling while the network is down, and its
	// outbox tries again later with the same key.
	c, err := evide.NewClientFromEnv(evide.WithRetries(0), evide.WithTimeout(5*time.Second))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	receipt := fmt.Sprintf("example:receipt:%d", time.Now().Unix())

	sale := outboxRow{Key: receipt, SoldAt: time.Now(), Total: 12100}
	if err := send(ctx, c, sale); err != nil {
		log.Fatal(err)
	}

	// A refund in person reverses the sale: a negative record with its own
	// key, naming the sale by its key. Without Total it reverses all of it.
	storno := outboxRow{Key: receipt + ":storno", SoldAt: time.Now(), Storno: receipt}
	if err := send(ctx, c, storno); err != nil {
		log.Fatal(err)
	}
}

// send posts one outbox row. It returns nil when the row is done (Evide
// has it; it keeps sending it to the Financial Administration itself), and
// an error when a person must look at it. A retryable failure stays in the
// outbox for the next run.
func send(ctx context.Context, c *evide.Client, row outboxRow) error {
	in := evide.RecordEETSale{
		IdempotencyKey: row.Key,
		Register:       "SANDBOX",
		SoldAt:         row.SoldAt,
	}
	if row.Storno != "" {
		in.StornoOfKey, in.Reason = row.Storno, evide.EETReasonRefund
	} else {
		in.Total = &row.Total
	}
	sale, created, err := c.RecordEETSale(ctx, in)
	switch {
	case err == nil:
		log.Printf("%s: created=%v status=%s receipt=%s pok=%v", row.Key, created, sale.Status, sale.ReceiptNumber, deref(sale.POK))
		return nil
	case evide.HasCode(err, "EET_STORNO_SALE_UNKNOWN"):
		log.Printf("%s: the sale has not arrived yet; send it first, retry later", row.Key)
		return nil // stays in the outbox
	case evide.IsRetryable(err):
		// The answer may have been lost: ask by key before posting again
		// (posting again with the same key is safe too).
		if found, lookupErr := c.GetEETSaleByKey(ctx, row.Key); lookupErr == nil {
			log.Printf("%s: it did arrive (status %s)", row.Key, found.Status)
			return nil
		}
		log.Printf("%s: %v; stays in the outbox", row.Key, err)
		return nil
	default:
		var p *evide.Problem
		if errors.As(err, &p) {
			return fmt.Errorf("%s needs a person: %s %s (request %s)", row.Key, p.Code, p.Detail, p.RequestID)
		}
		return err
	}
}

func deref(s *string) string {
	if s == nil {
		return "(not yet)"
	}
	return *s
}
