# Evide SDK for Go

[![Go Reference](https://pkg.go.dev/badge/github.com/evidecz/evide-go.svg)](https://pkg.go.dev/github.com/evidecz/evide-go)

The official Go SDK of the [Evide](https://evide.cz) API (`/api/v1`): issue
Czech invoices, payment requests and credit notes (PDF, ISDOC, UBL), report
payments and refunds, record **EET 2.0** sales, read the events feed and
verify webhooks. Standard library only.

- **Reference** (every endpoint, event and error code): https://api.evide.cz/api/v1/docs
- **Guides** (quick start, idempotency, EET, webhooks): https://api.evide.cz/api/v1/docs/guides/en
- **Go reference** of this package: https://pkg.go.dev/github.com/evidecz/evide-go
- **Examples**: [`examples/`](examples) (an EET till outbox, invoicing, webhooks)

## Installation

```sh
go get github.com/evidecz/evide-go
```

```go
import (
	evide "github.com/evidecz/evide-go"
	"github.com/evidecz/evide-go/webhook" // verifying webhook deliveries
)
```

## Requirements

Go 1.23 or newer. We support the two newest Go releases (CI runs both); an
older one may work but gets no fixes. No dependencies beyond the standard
library.

## Quick start

Create an **API key** in Evide (Nastavení › API klíče) with the scopes your
integration needs, and keep it in your secrets: it is shown once. A
**sandbox** organization's key (`ak_test_…`) is free and touches nothing
real.

```go
c, err := evide.NewClientFromEnv() // EVIDE_API_KEY, EVIDE_BASE_URL (https://api.evide.cz)
if err != nil {
	log.Fatal(err)
}
total := int64(12100) // haléře
sale, created, err := c.RecordEETSale(ctx, evide.RecordEETSale{
	IdempotencyKey: "pos1:receipt:12345", // your id of the receipt: retry with it
	Register:       "SANDBOX",
	SoldAt:         time.Now(),
	Total:          &total,
})
if err != nil {
	log.Fatal(err) // *evide.Problem: branch on its Code
}
log.Println(created, sale.Status, sale.POK)
```

## Configuration

`evide.NewClient(baseURL, apiKey, opts...)` or `evide.NewClientFromEnv(opts...)`:

| Option | Default | What |
|---|---|---|
| `WithRetries(n)` | 3 | Retries of a retryable failure; 0 when your outbox retries |
| `WithMaxWait(d)` | 30 s | Longest wait between retries; a longer `Retry-After` ends the call with the error |
| `WithTimeout(d)` | 60 s | Timeout of one attempt (apply after `WithHTTPClient`); bound the whole call with the context |
| `WithHTTPClient(h)` | `&http.Client{}` | Your transport (proxies, tracing, tests) |
| `WithInsecureHTTP()` | off | Allows plain http other than localhost (a test proxy); never in production |

The base URL must be https, except `localhost`, `127.0.0.1` and `::1`.

### Per-call options

| Call option | What |
|---|---|
| `evide.IdempotencyKey(key)` | Your `Idempotency-Key` for the POSTs without a business key (`CancelPaymentRequest`, `ReportEvent`, `ValidateVATID`, `CreateCreditNote` without its `IdempotencyKey`, the webhook endpoint writes, a raw `Request`), to make a retry of a whole job safe |

Every call takes a `context.Context`: its deadline and cancellation stop
the call, waits between retries included.

## Errors

An answer of Evide that is not a success is a `*evide.Problem` (RFC 9457).
Branch on its code, never on `Detail`:

```go
_, _, err := c.RecordEETSale(ctx, in)
switch {
case err == nil:
case evide.HasCode(err, "EET_STORNO_SALE_UNKNOWN"):
	// the sale has not arrived yet: send it first, then the storno
case evide.IsRetryable(err):
	// network, timeout, 429, 5xx: keep it and try again later with the same key
default:
	p, _ := evide.AsProblem(err)
	log.Printf("needs a person: %v (request %s)", p, evide.RequestID(err))
}
```

| Helper | Reports |
|---|---|
| `evide.HasCode(err, code)` | Evide's answer with that code (`SERIES_NOT_CONFIGURED`, `EET_REGISTER_UNKNOWN`, …) |
| `evide.IsNotFound(err)`, `evide.IsConflict(err)` | 404, 409 |
| `evide.IsRetryable(err)` | Worth trying again with the same arguments: no answer (network, timeout), 429, 5xx, `IDEMPOTENCY_REQUEST_IN_PROGRESS`. Everything else is final; a cancelled context is not retryable |
| `evide.AsProblem(err)` | The `*Problem`: `Status`, `Code`, `Detail`, `Fields`, `Violations`, `RequestID` |
| `evide.RequestID(err)` | The answer's `X-Request-Id`: quote it to support |

An answer that is not a problem document (a proxy's error page) is still a
`*Problem` with its HTTP status. A network error is a plain `error`
starting with `evide:`.

## Retries and idempotency

The client retries 429, 502, 503, 504, a duplicate still in progress
(`409 IDEMPOTENCY_REQUEST_IN_PROGRESS`) and network errors, up to
`WithRetries` times: after `Retry-After` when Evide sends one (plus a little
jitter), else 0.5 s, 1 s, 2 s with jitter.

Writes are retried only when safe. The routes with a **business key**
(an issue's `IdempotencyKey`, a payment's `ExternalRef`, an EET sale's
`IdempotencyKey`) answer a repeat with the first result (`created ==
false`). The POSTs without one get an `Idempotency-Key` made up per call,
the same on every retry. A DELETE is retried only when it never reached
Evide (429, a refused connection).

**With your own outbox** (a till, a job queue), set `WithRetries(0)` and
let the outbox retry `IsRetryable` errors with the same key. After a lost
answer you can ask first: `c.GetEETSaleByKey(ctx, key)` (404
`EET_SALE_NOT_FOUND` = it never arrived).

## Timeouts and cancellation

`WithTimeout` bounds one attempt; the context bounds the whole call
including retries:

```go
ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
defer cancel()
doc, err := c.GetDocument(ctx, id)
```

## Pagination

Each `List…` call returns one page; its iterator walks every page,
following the cursors. Breaking out of the loop stops fetching:

```go
for doc, err := range c.Documents(ctx, evide.ListParams{Brand: "bookitive", Limit: 200}) {
	if err != nil {
		return err
	}
	…
}
```

Iterators: `Documents`, `EETSales`, `Events`, `WebhookEndpoints`,
`WebhookDeliveries`, `AuditRecords`.

## Raw requests

`c.Request(ctx, method, path, query, in, &out)` reaches a route this
version does not know yet, with the same retries and errors (a POST or
PATCH gets an `Idempotency-Key`).

## Issue a document

```go
c, err := evide.NewClientFromEnv() // EVIDE_API_KEY, EVIDE_BASE_URL

doc, created, err := c.IssueDocument(ctx, evide.IssueDocument{
	Brand:              "bookitive",
	IdempotencyKey:     "commission:org_42:2026-10", // your id of what is billed
	ExternalRef:        "org_42:2026-10",
	CustomerExternalID: "org_42",
	Customer: &evide.Customer{
		Type: evide.CustomerBusiness, Name: "Pořadatel s.r.o.", Country: "CZ",
		CompanyID: "01234561", Email: "ucetni@poradatel.cz",
	},
	Lines: []evide.Line{
		{Name: "Provize za prodané vstupenky", Quantity: "1", Unit: "piece", UnitPrice: "2500"},
	},
})
switch {
case evide.HasCode(err, "SERIES_NOT_CONFIGURED"):
	// Evide is not set up for this brand yet
case err != nil:
	return err // retried already where safe; keep it in your outbox and try later
}
// Store doc.ID, doc.Number and doc.Links.Public with your billing row.
```

Every document has its PDF (`c.DocumentPDF`) and its ISDOC e-invoice
(`c.DocumentISDOC`, `doc.Links.ISDOC`): the Czech structured invoice a
business customer's accounting software imports. Offer both downloads to
business customers; Evide attaches the ISDOC to the e-mails it sends them.

Retrying with the same `IdempotencyKey` returns the same document
(`created == false`), so call it from an outbox drainer without fear of
duplicates.

Money the customer already paid goes in `Payments`: a card charged at
checkout, or their credit set off (`evide.PaidByCredit`). The
document shows it as prepaid and what is left to pay, and is issued paid
when it covers it:

```go
Payments: []evide.IssuePayment{{Method: evide.PaidByCredit, AmountMinor: 25000, Label: "Čerpání kreditu"}},
```

A refund of part of an invoice is a partial credit note:

```go
c.CreateCreditNote(ctx, doc.ID, evide.CreditNote{
	Reason: "Vrácené vstupenky", IdempotencyKey: "refund:order_77",
	Lines:  []evide.CreditLine{{Line: 2, Quantity: "3"}},
})
```

## Report a payment

```go
_, _, err = c.RecordPayment(ctx, doc.ID, evide.RecordPayment{
	Method: evide.PaidByCard, AmountMinor: doc.PayableMinor, Currency: doc.Currency,
	ExternalRef: paymentIntent.ID, // idempotent by it
})
```

A payment that pays a **payment request** in full makes Evide issue its
invoice; you hear about it from the `payment_request.invoiced` event.

## Report an overpayment sent back

```go
_, _, err = c.RefundOverpayment(ctx, doc.ID, evide.RefundOverpayment{
	AmountMinor: 800, Currency: "CZK",
	ExternalRef:          "return:" + returnID, // idempotent by it
	BankTransactionFioID: fioMovementID,      // the outgoing transfer
})
```

Not a credit note: the price did not change. Evide refuses more than the
invoice was overpaid (`NOTHING_TO_REFUND`).

## Report a credit note's refund

Money sent back for a cancelled order or a lower price goes against its
credit note, with the whole outgoing transfer:

```go
r, _, err := c.RefundCreditNote(ctx, creditNote.ID, evide.RefundCreditNote{
	AmountMinor: 36100, Currency: "CZK",
	ExternalRef:          "cancel:" + orderID, // idempotent by it
	BankTransactionFioID: fioMovementID,      // the outgoing transfer
})
// r.OverpaymentRefund: the part beyond the credit note, refunded as the
// credited document's overpayment (nil: none).
```

Evide pairs the transfer with the credit note (paid once refunded in
full). More than the credit note still owes back and the credited document
was overpaid is refused whole (`NOTHING_TO_REFUND`).

## Report a remittance (a carrier's COD payout)

When a payer sends **one transfer for many documents less its own** — a
carrier paying out the cash on delivery it collected less its invoice —
report what the transfer paid and deducted. Evide finds the transfer among
the bank lines (`Reference` is its variable symbol, `TotalMinor` its exact
amount), makes it the evidence of each item's payment and settles the
deductions on the payer's received documents.

```go
r, _, err := c.ReportRemittance(ctx, evide.ReportRemittance{
	ExternalRef: "packeta:invoice:6010491027", // idempotent by it
	Payer:       evide.RemittancePayer{CompanyID: "28408306"},
	Reference:   "6010491027", Currency: "CZK",
	TotalMinor:  207600 - 28908, // items less deductions; negative: we pay
	Items: []evide.RemittanceItemReport{{
		DocumentExternalRef: "order:25532191", AmountMinor: 207600,
		PaymentRef: "tiskarnik:order:25532191:paid:207600", // the payment you reported
	}},
	Deductions: []evide.RemittanceDeductionInput{{Number: "6010491027", AmountMinor: 28908}},
})
// r.Status: reported (its transfer not in the bank yet), matched, mismatch.
```

A COD payment you reported that no remittance evidenced within 21 days is
shown to the organization as waiting for its payout.

## Report contact payments (EET)

A key with `eet:write` (and `eet:read` for the lookups) reports each
contact payment; Evide signs it, sends it to FS, resends it until FS
confirms it and announces the POK (`eet.sale.confirmed`). Write the sale
with its key in your own outbox in the receipt's transaction and post it
until a 2xx or a 4xx answer; never post again to get a POK.

```go
sale, created, err := c.RecordEETSale(ctx, evide.RecordEETSale{
	IdempotencyKey: "s13:receipt:12345", // retry with the same key
	Register:       "POKLADNA1", ReceiptNumber: "12345",
	SoldAt:         paidAt, Total: ptr(int64(105000)), // haléře
	PrepaidLoad:    ptr(int64(100000)),                // credit top-up part
})
// sale.Status: confirmed (sale.POK), pending (Evide keeps resending), …
if evide.HasCode(err, "EET_STORNO_SALE_UNKNOWN") { /* post the sale first */ }
// After a lost response: c.GetEETSaleByKey(ctx, key); EET_SALE_NOT_FOUND = post it again.
```

A storno names its sale by `StornoOf` or `StornoOfKey`; its amounts default
to what is left of the sale.

## Report a payment returned without a document

An order paid by transfer and **cancelled before any document existed**
(no advance, no invoice), the whole amount sent back from the same account:
there is no document to report against, and none should be issued for a
supply that never happened. Report the return by its two Fio movements;
Evide pairs the bank lines with each other — now, or when its sync brings
them.

```go
r, created, err := c.ReportReturnedPayment(ctx, evide.ReportReturnedPayment{
	IncomingFioID: "28020222335", // the customer's transfer
	OutgoingFioID: "28020244494", // the money sent back
	AmountMinor:   25600, Currency: "CZK",
	ExternalRef:   "tiskarnik:return:42", // idempotent by it
	Note:          "Objednávka zrušena před vystavením dokladu",
})
switch {
case evide.HasCode(err, "IDEMPOTENCY_KEY_REUSED"):
	// the ref was reported with another body
case evide.HasCode(err, "BANK_TRANSACTION_RESOLVED"):
	// a line is paired, allocated or in another return already
case err != nil:
	return err
}
// r.Status: reported (a movement not synced yet), linked, withdrawn (a
// person took it back: report it corrected under the same ref).
```

Refused as well: amounts or currencies that differ (`PAYMENT_AMOUNT_INVALID`,
`PAYMENT_CURRENCY_MISMATCH`), the wrong direction
(`BANK_TRANSACTION_NOT_INCOMING`, `BANK_TRANSACTION_NOT_OUTGOING`), lines
on different accounts (`RETURNED_PAYMENT_ACCOUNTS_DIFFER`), money sent back
before it came (`RETURNED_PAYMENT_BEFORE_PAYMENT`). Money returned after a
document exists is that document's: `RefundOverpayment` or
`RefundCreditNote`.

## Receive events

Subscribe an endpoint in Evide (Nastavení › Webhooky, or
`CreateWebhookEndpoint`), keep its `whsec_…` secret, and verify every delivery:

```go
verifier, err := webhook.NewVerifier(os.Getenv("EVIDE_WEBHOOK_SECRET"))

http.HandleFunc("POST /webhooks/evide", func(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	ev, err := verifier.Verify(r.Header, body)
	if err != nil {
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}
	switch ev.Type {
	case evide.EventDocumentPaid:
		data, err := webhook.DecodeAs[evide.PaymentEvent](ev)
		if err != nil { … }
		markPaid(data.Document.ID) // idempotently: events can repeat
	}
	w.WriteHeader(http.StatusNoContent)
})
```

Events may arrive more than once and out of order: deduplicate on `ev.ID`
and trust the document's `Status`.

During a secret rotation (`c.RotateWebhookSecret`) Evide signs with both
secrets for the overlap: verify with
`webhook.NewMultiVerifier([]string{newSecret, oldSecret})` until it ends.

Without a public endpoint, read the same events from the feed:

```go
for ev, err := range c.Events(ctx, evide.EventsParams{Since: lastSeen.Add(-time.Minute)}) {
	…
}
```

## The seller's VAT status

```go
company, err := c.Company(ctx)
payer := company.RegisteredOn(evide.VATPayer, taxPoint) // Europe/Prague day
```

Evide is the only source of it: name the seller (and its DIČ) on
documents you render yourself from here, not from your configuration.
Send `PricesIncludeVAT` on every document; without it the brand's setting
in Evide decides (so clients of older SDK versions keep working).

## Prepayments (advance tax documents)

A payment received before the supply is taxable on its day. Issue a tax
document for it, then deduct it on the invoice:

```go
gross := true
adv, _, err := c.IssueDocument(ctx, evide.IssueDocument{
	Type: evide.TypeAdvance, Brand: "tiskarnik", IdempotencyKey: "order:42:advance:1",
	Customer: customer, PricesIncludeVAT: &gross, Lines: lines, // what the payment is for
	Payments: []evide.IssuePayment{{Method: evide.PaidByBankTransfer, AmountMinor: 36100, PaidOn: "2026-11-28"}},
})
inv, _, err := c.IssueDocument(ctx, evide.IssueDocument{
	Brand: "tiskarnik", IdempotencyKey: "order:42:v1", Customer: customer, PricesIncludeVAT: &gross,
	Lines: lines, AdvanceIDs: []string{adv.ID}, // deducted per rate; payable = the rest
})
```

Correct such an invoice with a full credit note (it releases its
advances) and a new invoice deducting them again. Credit an advance's
excess with gross credit lines (`CreditNote.PricesIncludeVAT`).

## Received and self-billed documents

```go
rec, _, err := c.PushReceivedDocument(ctx, evide.PushReceivedDocument{
	Brand: "tiskarnik", ExternalRef: "settlement:9202600012", Kind: evide.ReceivedInvoice, SelfBilled: true,
	Supplier: supplier, Number: "9202600012", IssueDate: "2026-11-30", TaxPointDate: "2026-11-30",
	Currency: "CZK", TotalMinor: 1210000, VATMode: evide.VATDeductible,
	VATLines: []evide.ReceivedVATLine{{RatePct: 21, BaseMinor: 1000000, VATMinor: 210000}},
	PDF: pdfBytes,
})
```

Stored approved under the organization's number (`rec.Number`) and
exported to the accountant; the same `ExternalRef` returns it again.

## Sandbox and test keys

A sandbox organization's key starts with `ak_test_` (`c.Sandbox()`);
`c.Organization(ctx)` says `Sandbox: true`, and its `APIKey` shows the
calling key (name, scopes, brands, expiry). A sandbox answers every route as
a real organization does; what would reach the outside world is refused
with `409 SANDBOX_NOT_ALLOWED`, and EET goes to the Financial
Administration's playground. A key with the scope `sandbox:reset` empties
it before a test run:
`c.ResetSandbox(ctx, evide.ResetSandbox{ConfirmName: "Acme – test"})`.

## Logging and what is redacted

The API key never leaves the client: printing it (`%v`, `%+v`, `%#v`)
shows `evide.Client(https://api.evide.cz/api/v1)`, and no error contains
the key. Every request sends `User-Agent: evide-sdk-go/<version>` and
`X-Office-SDK: go/<version>` (the header Evide's request log reads from
every SDK; its name predates the product's).

## Versioning

This module follows [semantic versioning](https://semver.org). While it is
0.x, a minor version may rename an identifier; the
[CHANGELOG](CHANGELOG.md) says so. The API's v1 only grows: new fields and
operations, never a removed one. `evide.Version` is this release's version.

## Migrating from the private module

Before v0.11.0 the SDK was the private module
`github.com/jetlio/office/backend/sdk`. The calls, types and fields are the
same; change the imports and the qualifiers:

| Before | Now |
|---|---|
| `…/backend/sdk/officeapi` and `…/backend/sdk/client` | `evide "github.com/evidecz/evide-go"` |
| `…/backend/sdk/webhook` | `github.com/evidecz/evide-go/webhook` |
| `officeapi.X` | `evide.X` |
| `client.New(base, key, …)` | `evide.NewClient(base, key, …)` |
| `client.HasCode`, `client.IdempotencyKey`, `client.WithRetries`, … | `evide.HasCode`, `evide.IdempotencyKey`, `evide.WithRetries`, … |

```sh
gofmt -w -r 'client.New -> evide.NewClient' .
sed -i 's#github.com/jetlio/office/backend/sdk/webhook#github.com/evidecz/evide-go/webhook#; s#"github.com/jetlio/office/backend/sdk/\(officeapi\|client\)"#evide "github.com/evidecz/evide-go"#; s/\bofficeapi\./evide./g; s/\bclient\.\([A-Z]\)/evide.\1/g' $(grep -rl 'jetlio/office/backend/sdk' --include='*.go' .)
goimports -w .
```

(Check `client.` replacements against your own variables named `client`.)

## Support

- Questions about the API, keys or your organization: [evide.cz/kontakt](https://evide.cz/kontakt/)
- A bug in the SDK: an [issue](https://github.com/evidecz/evide-go/issues)
- A security vulnerability: privately, see [SECURITY.md](SECURITY.md)

## Contributing

This repository is a mirror: the SDK is developed in Evide's own
repository, next to the API it describes, and copied here on every change.
Issues are welcome here; a pull request is applied upstream and comes back
with the next sync. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE)
