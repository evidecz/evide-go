// Package evide is the official Go SDK of the Evide API (/api/v1): issue
// invoices, payment requests and credit notes, report payments and
// refunds, record EET 2.0 sales, read the events feed and manage webhook
// endpoints. Signed webhook deliveries are verified by the subpackage
// webhook.
//
// The package holds both the API's v1 types (requests, documents,
// payments, EET sales, events, problems), which the server uses too, so
// they cannot drift apart, and the Client that calls the API with them.
// It has no dependencies beyond the standard library.
//
// # Quick start
//
//	c, err := evide.NewClientFromEnv() // EVIDE_API_KEY, EVIDE_BASE_URL
//	if err != nil {
//		log.Fatal(err)
//	}
//	total := int64(105000) // haléře
//	sale, created, err := c.RecordEETSale(ctx, evide.RecordEETSale{
//		IdempotencyKey: "pos1:receipt:12345", // the same on every retry
//		Register:       "POKLADNA1",
//		SoldAt:         time.Now(),
//		Total:          &total,
//	})
//	switch {
//	case evide.HasCode(err, "EET_REGISTER_UNKNOWN"):
//		// the setup needs a person
//	case evide.IsRetryable(err):
//		// keep it in your outbox and try again later with the same key
//	case err != nil:
//		log.Fatal(err)
//	default:
//		log.Println(created, sale.Status, sale.POK)
//	}
//
// # Retries and idempotency
//
// Every write is idempotent on the server: by its business key (an
// issue's IdempotencyKey, a payment's ExternalRef, an EET sale's
// IdempotencyKey) or by the Idempotency-Key header, which the client makes
// up for the other POSTs (the IdempotencyKey call option sets your own).
// So the client retries rate-limited (429) and unavailable (502, 503,
// 504) answers, a duplicate still in progress (409
// IDEMPOTENCY_REQUEST_IN_PROGRESS) and network errors, honouring
// Retry-After (WithRetries, WithMaxWait).
//
// # Errors
//
// An answer of Evide that is not a success is a *Problem (RFC 9457):
// branch on its Code with HasCode, or on the status with IsNotFound and
// IsConflict; IsRetryable tells a failure worth retrying from a final one.
// RequestID is what to quote to support.
//
// # Compatibility
//
// The API's v1 only grows. This module follows semantic versioning; while
// it is 0.x, a minor version may rename an identifier, and the CHANGELOG
// says so.
package evide
