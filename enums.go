package evide

// DocumentType is what a document is.
type DocumentType string

// The document types.
const (
	TypeInvoice        DocumentType = "invoice"
	TypeCreditNote     DocumentType = "credit_note"
	TypePaymentRequest DocumentType = "payment_request" // výzva k platbě: paying it issues the invoice
	// TypeAdvance is a tax document for a payment received before the
	// supply (daňový doklad k přijaté platbě, § 28(1) ZDPH): a VAT payer
	// owes the VAT of a prepayment on the day it arrives. The invoice for
	// the supply deducts it (IssueDocument.AdvanceIDs, § 37a).
	TypeAdvance DocumentType = "advance"
)

// BuyerKind says whether a document names its buyer: named (a customer),
// or anonymous ("Konečný spotřebitel": no buyer's details; a VAT payer's
// invoice is then a simplified tax document, up to 10 000 Kč).
type BuyerKind string

// The buyer kinds.
const (
	BuyerNamed     BuyerKind = "named"
	BuyerAnonymous BuyerKind = "anonymous"
)

// DocumentStatus is where a document stands; it follows its payments.
type DocumentStatus string

// The document states.
const (
	StatusIssued        DocumentStatus = "issued"
	StatusPartiallyPaid DocumentStatus = "partially_paid"
	StatusPaid          DocumentStatus = "paid"
	StatusCancelled     DocumentStatus = "cancelled"
	// StatusVoid is a credit note issued by mistake and voided.
	StatusVoid DocumentStatus = "void"
)

// Supply decides the place of supply for VAT.
type Supply string

// The kinds of supply.
const (
	SupplyService  Supply = "service"  // a general service
	SupplyEService Supply = "eservice" // an electronically supplied service
	SupplyGoods    Supply = "goods"    // goods (printed matter, products)
)

// PaymentMethod is how the customer is asked to pay a document.
type PaymentMethod string

// The payment methods a document asks for.
const (
	PayBankTransfer   PaymentMethod = "bankTransfer"
	PayCard           PaymentMethod = "card"
	PayCash           PaymentMethod = "cash"
	PayCashOnDelivery PaymentMethod = "cashOnDelivery"
)

// PaidBy is how a reported payment was made.
type PaidBy string

// How a reported payment was made.
const (
	PaidByCard         PaidBy = "card"
	PaidByBankTransfer PaidBy = "bank_transfer"
	PaidByCash         PaidBy = "cash"
	PaidByOther        PaidBy = "other"
	// PaidByCredit sets off the customer's credit or an earlier prepayment
	// (zápočet).
	PaidByCredit PaidBy = "credit"
)

// CustomerType distinguishes businesses from consumers.
type CustomerType string

// The customer types.
const (
	CustomerBusiness CustomerType = "b2b"
	CustomerConsumer CustomerType = "b2c"
)
