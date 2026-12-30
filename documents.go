package evide

import "time"

// Customer is a buyer: inline on an issue request, or upserted with the
// product's own id (PUT /customers/{brand}/{externalId}).
type Customer struct {
	Type       CustomerType `json:"type" example:"b2b" enums:"b2b,b2c" validate:"required,oneof=b2b b2c"`
	Name       string       `json:"name" example:"Odběratel s.r.o." validate:"required,max=200"`
	Street     string       `json:"street,omitempty" example:"Lupáčova 123/4" validate:"max=200"`
	City       string       `json:"city,omitempty" example:"Praha" validate:"max=100"`
	PostalCode string       `json:"postalCode,omitempty" example:"130 00" validate:"max=20"`
	Country    string       `json:"country" example:"CZ" validate:"required,iso3166_1_alpha2"`
	CompanyID  string       `json:"companyId,omitempty" example:"01234561" validate:"max=40"`
	VATID      string       `json:"vatId,omitempty" example:"CZ01234561" validate:"max=40"`
	Email      string       `json:"email,omitempty" example:"ucetni@odberatel.cz" validate:"omitempty,email,max=200"`
	// Lang is the customer's document language (cs, en); empty = the
	// brand's default.
	Lang string `json:"lang,omitempty" example:"cs" validate:"omitempty,oneof=cs en"`
}

// CustomerRecord is a stored customer.
type CustomerRecord struct {
	ID string `json:"id" example:"723411443412975640" validate:"required"`
	// ExternalID is the product's own id of the customer (per brand).
	ExternalID string `json:"externalId,omitempty" example:"org_42"`
	Customer
	// VIESValid is the last VIES answer for the VAT ID, when checked.
	VIESValid *bool `json:"viesValid,omitempty" example:"true"`
}

// Line is one invoiced item. Quantity and unit price are exact decimal
// strings ("1", "12.5", "-500").
type Line struct {
	Name        string `json:"name" example:"Provize za prodané vstupenky" validate:"required,max=300"`
	Description string `json:"description,omitempty" example:"Koncert 12. 11. 2026" validate:"max=1000"`
	Quantity    string `json:"quantity" example:"1" validate:"required,decimal"`
	// Unit is a GOBL unit key (piece, h, day, mon, yr, …) or a UN/ECE code.
	Unit      string `json:"unit" example:"piece" validate:"required,max=20"`
	UnitPrice string `json:"unitPrice" example:"2500" validate:"required,decimal"`
	// VATRate: general (21 %, default) or reduced (12 %); applies to a
	// domestic supply of a VAT payer, ignored otherwise.
	VATRate string `json:"vatRate,omitempty" example:"general" enums:"general,reduced" validate:"omitempty,oneof=general reduced"`
}

// IssueDocument issues an invoice or a payment request (POST /documents).
type IssueDocument struct {
	// Type: invoice (default), payment_request (výzva k platbě: not a
	// tax document; when paid, Evide issues the invoice) or advance (a
	// tax document for a payment received before the supply: its lines are
	// what the payment is for, at gross prices; Payments must cover it
	// exactly; the tax point is the day the payment arrived; only for a
	// supply taxed with Czech VAT, else ADVANCE_NOT_TAXABLE).
	Type  DocumentType `json:"type,omitempty" example:"invoice" enums:"invoice,payment_request,advance" validate:"omitempty,oneof=invoice payment_request advance"`
	Brand string       `json:"brand" example:"bookitive" validate:"required,slug"`
	// IdempotencyKey makes retries safe: the same key (per brand) returns
	// the document it issued (200 instead of 201). Use the product's own
	// id of what is being billed.
	IdempotencyKey string `json:"idempotencyKey" example:"bookitive:org_42:2026-10" validate:"required,max=200"`
	// ExternalRef is the product's reference, searchable later.
	ExternalRef string `json:"externalRef,omitempty" example:"org_42:2026-10" validate:"max=200"`
	// The buyer: a stored customer by Evide id, the product's own id
	// (customerExternalId, remembered per brand) with inline data, or
	// inline data alone.
	CustomerID         string    `json:"customerId,omitempty" example:"723411443412975640"`
	CustomerExternalID string    `json:"customerExternalId,omitempty" example:"org_42" validate:"max=200"`
	Customer           *Customer `json:"customer,omitempty"`
	// AnonymousBuyer issues the document without the buyer's details
	// ("Konečný spotřebitel"), instead of a customer: for a VAT payer only
	// a domestic supply up to 10 000 Kč incl. VAT, a simplified tax
	// document (§ 30 ZDPH; BUYER_DETAILS_REQUIRED above,
	// ANONYMOUS_BUYER_NOT_ALLOWED for reverse charge and intra-EU
	// supplies); for a non-payer at any amount. Earlier clients'
	// customerExternalId "anonymous-consumer", or a customer named only
	// "Konečný spotřebitel" without IDs and address, mean the same.
	AnonymousBuyer *AnonymousBuyer `json:"anonymousBuyer,omitempty"`
	Lines          []Line          `json:"lines" validate:"required,min=1,max=500,dive"`
	// PricesIncludeVAT: the unit prices are gross (what the customer pays;
	// VAT carved out per rate, § 37(2) ZDPH) or net (VAT added on top).
	// Absent = the brand's setting in Evide (older clients keep working);
	// send it always, so the document never depends on that setting. Only
	// matters once the seller is a VAT payer.
	PricesIncludeVAT *bool `json:"pricesIncludeVat,omitempty" example:"true"`
	// Currency (ISO 4217); default CZK. A foreign currency gets the ČNB
	// rate of the tax point.
	Currency string `json:"currency,omitempty" example:"CZK" validate:"omitempty,iso4217"`
	// Dates default to today (Europe/Prague); the tax point (DUZP) to the
	// issue date (none on a payment request); the due date to the brand's
	// term.
	IssueDate     string        `json:"issueDate,omitempty" example:"2026-11-01" validate:"omitempty,datetime=2006-01-02"`
	TaxPointDate  string        `json:"taxPointDate,omitempty" example:"2026-10-31" validate:"omitempty,datetime=2006-01-02"`
	DueDate       string        `json:"dueDate,omitempty" example:"2026-11-15" validate:"omitempty,datetime=2006-01-02"`
	Supply        Supply        `json:"supply,omitempty" example:"service" enums:"service,eservice,goods" validate:"omitempty,oneof=service eservice goods"`
	PaymentMethod PaymentMethod `json:"paymentMethod,omitempty" example:"bankTransfer" enums:"bankTransfer,card,cash,cashOnDelivery" validate:"omitempty,oneof=bankTransfer card cash cashOnDelivery"`
	// Lang (cs, en) defaults to the customer's language, then the brand's.
	Lang string `json:"lang,omitempty" example:"cs" validate:"omitempty,oneof=cs en"`
	Note string `json:"note,omitempty" validate:"max=2000"`
	// VariableSymbol replaces the one made from the number (digits, up to
	// 10): the product's own payment reference (e.g. its order number),
	// for a bank account the product matches itself (matching "product");
	// refused for an account Evide matches (VARIABLE_SYMBOL_NOT_ALLOWED).
	VariableSymbol string `json:"variableSymbol,omitempty" example:"4567890123" validate:"omitempty,numeric,max=10"`
	// SendEmail: false = Evide does not e-mail the document (only brands
	// whose delivery is office send at all).
	SendEmail *bool `json:"sendEmail,omitempty" example:"false"`
	// Payments made before or at issue: a card charged at checkout, cash
	// taken, the customer's credit set off. They do not change the totals
	// or the tax base; the document shows them and what is left to pay
	// (EN 16931 BT-113), and is issued as paid when they cover it.
	Payments []IssuePayment `json:"payments,omitempty" validate:"max=20,dive"`
	// AdvanceIDs are advance tax documents (type advance) of the same
	// brand, customer and currency that this invoice settles: each is
	// deducted per VAT rate (§ 37a ZDPH, "Odpočet zálohy …"), so the
	// invoice's VAT and payable are only the rest. An advance is deducted
	// once (ADVANCE_ALREADY_DEDUCTED); the invoice's prices must be gross.
	AdvanceIDs []string `json:"advanceIds,omitempty" validate:"max=20,dive,numeric"`
}

// AnonymousBuyer is a buyer without details. Email is a one-off address
// for this document's e-mails: kept on the document only, never printed,
// never stored on a customer.
type AnonymousBuyer struct {
	Email string `json:"email,omitempty" example:"jana@example.cz" validate:"omitempty,email,max=200"`
}

// IssuePayment is a payment made before or at issue.
type IssuePayment struct {
	Method      PaidBy `json:"method" example:"credit" enums:"card,bank_transfer,cash,credit,other" validate:"required,oneof=card bank_transfer cash credit other"`
	AmountMinor int64  `json:"amountMinor" example:"25000" validate:"required,gt=0"`
	// PaidOn defaults to the issue date and may not be after it.
	PaidOn string `json:"paidOn,omitempty" example:"2026-11-01" validate:"omitempty,datetime=2006-01-02"`
	// ExternalRef is the payment's id (a Stripe PaymentIntent pi_…).
	ExternalRef string `json:"externalRef,omitempty" example:"pi_3PqZ…" validate:"max=200"`
	Note        string `json:"note,omitempty" validate:"max=500"`
	// Label replaces the printed one ("Uhrazeno kartou", "Odpočet
	// kreditu"), in the document's language.
	Label string `json:"label,omitempty" example:"Čerpání kreditu" validate:"max=100"`
	// BankTransactionFioID is the Fio movement id of a bank transfer the
	// product paired itself: Evide links the payment to that bank line
	// (now, or when its sync brings it), so the line never waits in the
	// reconciliation queue. Omitted for card, cash and other payments.
	BankTransactionFioID string `json:"bankTransactionFioId,omitempty" example:"1148734530" validate:"omitempty,numeric,max=20"`
}

// Display holds a document's values formatted in its language, for the
// product's own e-mails and UI.
type Display struct {
	Number    string `json:"number" example:"326110001" validate:"required"`
	KindLabel string `json:"kindLabel" example:"Faktura" validate:"required"`
	Total     string `json:"total" example:"1 250,00 Kč" validate:"required"`
	IssueDate string `json:"issueDate" example:"1. 11. 2026" validate:"required"`
	DueDate   string `json:"dueDate,omitempty" example:"15. 11. 2026"`
}

// Links are where a document's files are.
type Links struct {
	// PDF, ISDOC and UBL are product API URLs (authenticated with the
	// key). ISDOC is the Czech e-invoice the customer's accounting software
	// imports; UBL the EU standard one (EN 16931), absent on documents
	// imported from an older system.
	PDF   string `json:"pdf" example:"https://api.evide.cz/api/v1/documents/723411443412975650/pdf" validate:"required"`
	ISDOC string `json:"isdoc" example:"https://api.evide.cz/api/v1/documents/723411443412975650/isdoc" validate:"required"`
	UBL   string `json:"ubl,omitempty" example:"https://api.evide.cz/api/v1/documents/723411443412975650/ubl"`
	// Public is the customer's link to the PDF, no sign-in.
	Public string `json:"public" example:"https://api.evide.cz/d/q3Vb…" validate:"required"`
}

// DocumentCustomer is the buyer as the document was issued to them.
type DocumentCustomer struct {
	ID         string       `json:"id" example:"723411443412975640" validate:"required"`
	Type       CustomerType `json:"type" example:"b2b" enums:"b2b,b2c" validate:"required"`
	Name       string       `json:"name" example:"Odběratel s.r.o." validate:"required"`
	Street     string       `json:"street,omitempty" example:"Lupáčova 123/4"`
	City       string       `json:"city,omitempty" example:"Praha"`
	PostalCode string       `json:"postalCode,omitempty" example:"130 00"`
	Country    string       `json:"country" example:"CZ" validate:"required"`
	CompanyID  string       `json:"companyId,omitempty" example:"01234561"`
	VATID      string       `json:"vatId,omitempty" example:"CZ01234561"`
	Email      string       `json:"email,omitempty" example:"ucetni@odberatel.cz"`
}

// Document is an issued document: an invoice, a credit note or a payment
// request. Issued documents never change except their status.
type Document struct {
	ID       string           `json:"id" example:"723411443412975650" validate:"required"`
	Brand    string           `json:"brand" example:"bookitive" validate:"required"`
	Type     DocumentType     `json:"type" example:"invoice" enums:"invoice,credit_note,payment_request,advance" validate:"required"`
	Number   string           `json:"number" example:"326110001" validate:"required"`
	Status   DocumentStatus   `json:"status" example:"issued" enums:"issued,partially_paid,paid,cancelled,void" validate:"required"`
	Customer DocumentCustomer `json:"customer" validate:"required"`
	// BuyerKind: anonymous when the document names no buyer (customer
	// then reads "Konečný spotřebitel" with the one-off e-mail, if any).
	BuyerKind BuyerKind `json:"buyerKind" example:"named" enums:"named,anonymous" validate:"required"`
	// Dates (YYYY-MM-DD). A payment request's tax point equals its issue
	// date and means nothing; its invoice carries the real one.
	IssueDate    string `json:"issueDate" example:"2026-11-01" validate:"required"`
	TaxPointDate string `json:"taxPointDate" example:"2026-10-31" validate:"required"`
	DueDate      string `json:"dueDate,omitempty" example:"2026-11-15"`
	Currency     string `json:"currency" example:"CZK" validate:"required"`
	// Amounts in minor units are positive for every type: a credit note's
	// reduce its invoice (its display total shows the minus).
	TotalMinor   int64 `json:"totalMinor" example:"125000" validate:"required"`
	TaxMinor     int64 `json:"taxMinor" example:"0" validate:"required"`
	PayableMinor int64 `json:"payableMinor" example:"125000" validate:"required"`
	// PaidMinor is what has been paid (or set off) on an invoice or a
	// payment request so far; more than payable is an overpayment.
	PaidMinor int64 `json:"paidMinor" example:"125000"`
	// CreditedMinor is what credit notes took off an invoice.
	CreditedMinor int64 `json:"creditedMinor,omitempty" example:"0"`
	// OutstandingMinor is what is left to pay: payable less credited less
	// paid (0 when paid or cancelled).
	OutstandingMinor int64 `json:"outstandingMinor" example:"0"`
	// VATStatus is the seller's at the tax point; Treatment the VAT rule
	// applied (notSubject for a non-payer).
	VATStatus      string        `json:"vatStatus" example:"nonPayer" enums:"nonPayer,identifiedPerson,payer" validate:"required"`
	Treatment      string        `json:"treatment" example:"notSubject" enums:"notSubject,domestic,reverseCharge,intraCommunity,oss,outsideScope" validate:"required"`
	Supply         Supply        `json:"supply" example:"service" enums:"service,eservice,goods" validate:"required"`
	Lang           string        `json:"lang" example:"cs" validate:"required"`
	PaymentMethod  PaymentMethod `json:"paymentMethod,omitempty" example:"bankTransfer"`
	VariableSymbol string        `json:"variableSymbol,omitempty" example:"326110001"`
	// PrecedingDocumentID: a credit note's invoice, or the payment request
	// an invoice settles.
	PrecedingDocumentID string    `json:"precedingDocumentId,omitempty" example:"723411443412975649"`
	IdempotencyKey      string    `json:"idempotencyKey,omitempty" example:"bookitive:org_42:2026-10"`
	ExternalRef         string    `json:"externalRef,omitempty" example:"org_42:2026-10"`
	CreatedAt           time.Time `json:"createdAt" validate:"required"`
	Display             Display   `json:"display" validate:"required"`
	Links               Links     `json:"links" validate:"required"`
}

// DocumentList is a page of documents, newest first; NextCursor fetches
// the next page.
type DocumentList struct {
	Documents  []Document `json:"documents" validate:"required"`
	NextCursor string     `json:"nextCursor,omitempty" example:"eyJpIjoiMjAyNi0xMS0wMSIsImQiOjF9"`
}

// CreditNote corrects an invoice with a credit note (POST
// /documents/{id}/credit-notes): in full, or the given parts of its lines.
// The credit notes of an invoice never credit more than it is for; it is
// cancelled once fully credited, otherwise it owes less.
type CreditNote struct {
	Reason string `json:"reason" example:"Storno objednávky" validate:"required,max=500"`
	// IssueDate defaults to today.
	IssueDate string `json:"issueDate,omitempty" example:"2026-11-05" validate:"omitempty,datetime=2006-01-02"`
	// Lines credits parts of the invoice's lines; none = the whole invoice
	// (only when nothing was credited yet).
	Lines []CreditLine `json:"lines,omitempty" validate:"max=500,dive"`
	// PricesIncludeVAT: the lines' unit prices are gross (what the
	// customer paid per unit, VAT carved out of the credited sum per rate),
	// for a document issued at gross prices; default net, as stored. A
	// line deducting an advance cannot be credited by itself.
	PricesIncludeVAT bool `json:"pricesIncludeVat,omitempty" example:"true"`
	// IdempotencyKey is required with lines: the same key answers the
	// credit note it issued (200).
	IdempotencyKey string `json:"idempotencyKey,omitempty" example:"refund:order_77" validate:"max=200"`
}

// CreditLine credits part of one invoice line. Quantity and unit price are
// magnitudes; the line's sign applies.
type CreditLine struct {
	// Line is the invoice's line number, from 1, in issue order.
	Line int `json:"line" example:"2" validate:"required,min=1"`
	// Quantity is how many of its units (default all).
	Quantity string `json:"quantity,omitempty" example:"3" validate:"omitempty,max=40"`
	// UnitPrice is the price per unit to credit (default the line's; less
	// credits a price reduction).
	UnitPrice string `json:"unitPrice,omitempty" example:"120" validate:"omitempty,max=40"`
}

// CancelPaymentRequest cancels an unpaid payment request (no credit note:
// a request is not an accounting document).
type CancelPaymentRequest struct {
	Reason string `json:"reason,omitempty" example:"Objednávka zrušena" validate:"max=500"`
}

// ReportEvent tells Evide what the product did with a document, for its
// timeline (POST /documents/{id}/events).
type ReportEvent struct {
	// Kind: emailed (the product sent the document to the customer).
	Kind string `json:"kind" example:"emailed" enums:"emailed" validate:"required,oneof=emailed"`
	To   string `json:"to,omitempty" example:"ucetni@odberatel.cz" validate:"omitempty,email,max=200"`
	// At defaults to now.
	At *time.Time `json:"at,omitempty"`
}
