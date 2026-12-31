package evide

import (
	"encoding/json"
	"time"
)

// EventType names what happened.
type EventType string

// The event types (the "type" of an Event).
const (
	// EventDocumentIssued means a document was issued (an invoice, a credit
	// note, a payment request, the invoice of a paid request). Data:
	// DocumentEvent.
	EventDocumentIssued EventType = "document.issued"
	// EventDocumentPaid / EventDocumentPartiallyPaid: a payment changed the
	// document's status. Data: PaymentEvent.
	EventDocumentPaid          EventType = "document.paid"
	EventDocumentPartiallyPaid EventType = "document.partially_paid"
	// EventDocumentCredited means an invoice was credited, in full or in part.
	// Data: CreditedEvent.
	EventDocumentCredited EventType = "document.credited"
	// EventDocumentCancelled means an unpaid payment request was cancelled. Data:
	// DocumentEvent.
	EventDocumentCancelled EventType = "document.cancelled"
	// EventDocumentVoided means a credit note issued by mistake (never sent to
	// the customer, nothing paid on it) was voided; its invoice owes as
	// before. Data: VoidedEvent.
	EventDocumentVoided EventType = "document.voided"
	// EventPaymentReceived means a payment was booked on a document (from the
	// bank, the product or by hand). Data: PaymentEvent.
	EventPaymentReceived EventType = "payment.received"
	// EventPaymentRequestInvoiced means a paid payment request got its invoice.
	// Data: InvoicedEvent.
	EventPaymentRequestInvoiced EventType = "payment_request.invoiced"
	// EventDocumentOverdue means an invoice or payment request still owes the
	// day after its due date; sent once. Data: DocumentEvent.
	EventDocumentOverdue EventType = "document.overdue"
	// EventDocumentPublicLinkRotated means someone in Evide replaced the
	// document's public link (a link sent to the wrong person); the old
	// Links.Public answers 404 from now on. A product that stores it takes
	// the new one from Document.Links.Public. Data: DocumentEvent.
	EventDocumentPublicLinkRotated EventType = "document.public_link_rotated"

	// EET events belong to the organization (Brand is empty): every
	// record of the organization, a product's or a payment marked in
	// person in Evide (EETSale.Source tells).
	//
	// EventEETSaleConfirmed means FS confirmed a sale (status confirmed with
	// its POK, or verified in verification mode). Data: EETSaleEvent.
	EventEETSaleConfirmed EventType = "eet.sale.confirmed"
	// EventEETSaleFailed means FS refused a sale's data; a person in Evide
	// must act. Data: EETSaleEvent.
	EventEETSaleFailed EventType = "eet.sale.failed"
	// EventEETSaleOverdue means a sale still has no POK a day after it was
	// sold (the 48 h limit is near); sent once. Data: EETSaleEvent.
	EventEETSaleOverdue EventType = "eet.sale.overdue"
	// EventEETStatusChanged means the set of problems changed (e.g. the
	// certificate expires in 21 days, or all is well again). Data:
	// EETStatusEvent.
	EventEETStatusChanged EventType = "eet.status.changed"

	// EventWebhookPing is a test event sent to one endpoint on request
	// (POST /webhook-endpoints/{id}/test or the app); never in the events
	// feed. Data: WebhookPingEvent.
	EventWebhookPing EventType = "webhook.ping"
)

// EventVersion is the version of the event payloads in this package.
const EventVersion = 1

// Event is what a webhook delivers, signed (Standard Webhooks). Data is one
// of the *Event payloads, by Type.
type Event struct {
	ID         string    `json:"id" example:"evt_723411443412975800" validate:"required"`
	Type       EventType `json:"type" example:"document.issued" validate:"required"`
	Version    int       `json:"version" example:"1" validate:"required"`
	OccurredAt time.Time `json:"occurredAt" validate:"required"`
	OrgID      string    `json:"orgId" example:"723411443412975617" validate:"required"`
	// Brand is the document's brand; empty for the organization's events
	// (eet.*), which an endpoint narrowed to brands does not receive.
	Brand string          `json:"brand" example:"bookitive"`
	Data  json.RawMessage `json:"data" swaggertype:"object" validate:"required"`
}

// DocumentEvent carries a document.
type DocumentEvent struct {
	Document Document `json:"document" validate:"required"`
}

// PaymentEvent carries a payment and its document as it stands after it.
type PaymentEvent struct {
	Document Document `json:"document" validate:"required"`
	Payment  Payment  `json:"payment" validate:"required"`
}

// CreditedEvent carries the credited invoice (as it stands after it) and
// the credit note. Fully: the invoice is now credited in full (cancelled);
// otherwise it owes less (see its outstandingMinor).
type CreditedEvent struct {
	Document   Document `json:"document" validate:"required"`
	CreditNote Document `json:"creditNote" validate:"required"`
	Fully      bool     `json:"fully" example:"true"`
}

// VoidedEvent carries the invoice as it is again and the voided credit
// note (status void: it credits nothing, its number stays used).
type VoidedEvent struct {
	Document   Document `json:"document" validate:"required"`
	CreditNote Document `json:"creditNote" validate:"required"`
}

// InvoicedEvent carries a paid payment request and its invoice.
type InvoicedEvent struct {
	Request Document `json:"request" validate:"required"`
	Invoice Document `json:"invoice" validate:"required"`
}

// EETSaleEvent carries a sale as it stands after the change.
type EETSaleEvent struct {
	Sale EETSale `json:"sale" validate:"required"`
}

// EETStatusEvent carries the organization's EET status after the change.
type EETStatusEvent struct {
	Status EETStatus `json:"status" validate:"required"`
}
