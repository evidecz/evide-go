package evide

import "time"

// RecordPayment reports a payment the product received for a document
// (POST /documents/{id}/payments): a card charge, a transfer it matched
// itself, cash. Idempotent by ExternalRef per document. A payment that
// settles a payment request makes Evide issue its invoice.
type RecordPayment struct {
	Method      PaidBy `json:"method" example:"card" enums:"card,bank_transfer,cash,credit,other" validate:"required,oneof=card bank_transfer cash credit other"`
	AmountMinor int64  `json:"amountMinor" example:"125000" validate:"required,gt=0"`
	Currency    string `json:"currency" example:"CZK" validate:"required,iso4217"`
	// PaidOn defaults to today.
	PaidOn string `json:"paidOn,omitempty" example:"2026-11-03" validate:"omitempty,datetime=2006-01-02"`
	// ExternalRef is the payment's id in the product or provider (a Stripe
	// PaymentIntent pi_…); the same one twice is the same payment.
	ExternalRef string `json:"externalRef" example:"pi_3PqZ…" validate:"required,max=200"`
	Note        string `json:"note,omitempty" validate:"max=500"`
	// BankTransactionFioID is the Fio movement id of the bank transfer it
	// was paid by, when the product paired it itself: Evide links the bank
	// line (now, or when its sync brings it). Sent again with the
	// externalRef of a payment recorded without it, it links that payment.
	BankTransactionFioID string `json:"bankTransactionFioId,omitempty" example:"1148734530" validate:"omitempty,numeric,max=20"`
	// LinkOnly only ties BankTransactionFioID to the payment already
	// recorded under ExternalRef (a backfill) and never records a new one:
	// 404 PAYMENT_NOT_FOUND when there is none.
	LinkOnly bool `json:"linkOnly,omitempty"`
}

// Payment is a booked payment of a document.
type Payment struct {
	ID          string    `json:"id" example:"723411443412975700" validate:"required"`
	DocumentID  string    `json:"documentId" example:"723411443412975650" validate:"required"`
	Method      PaidBy    `json:"method,omitempty" example:"card"`
	AmountMinor int64     `json:"amountMinor" example:"125000" validate:"required"`
	Currency    string    `json:"currency" example:"CZK" validate:"required"`
	PaidOn      string    `json:"paidOn" example:"2026-11-03" validate:"required"`
	ExternalRef string    `json:"externalRef,omitempty" example:"pi_3PqZ…"`
	CreatedAt   time.Time `json:"createdAt" validate:"required"`
}

// RefundOverpayment reports money the product sent back of what a customer
// paid beyond the invoice (two transfers of a 76 Kč order: 64 + 20, 8 Kč
// returned). Not a credit note: the price did not change — a refund for a
// lower price is a credit note and its refund. The invoice must hold that
// much overpayment: report the transfers it was paid by whole.
type RefundOverpayment struct {
	AmountMinor int64  `json:"amountMinor" example:"800" validate:"required,gt=0"`
	Currency    string `json:"currency" example:"CZK" validate:"required,iso4217"`
	// RefundedOn defaults to the day the bank booked it (else today).
	RefundedOn string `json:"refundedOn,omitempty" example:"2026-12-21" validate:"omitempty,datetime=2006-01-02"`
	// ExternalRef is the refund's id in the product; the same one twice is
	// the same refund.
	ExternalRef string `json:"externalRef" example:"tiskarnik:return:42" validate:"required,max=200"`
	// BankTransactionFioID is the Fio movement id of the outgoing transfer
	// that sent it back: Evide links the bank line now, or when its sync
	// brings it.
	BankTransactionFioID string `json:"bankTransactionFioId" example:"28016299123" validate:"required,numeric,max=20"`
	Note                 string `json:"note,omitempty" validate:"max=500"`
}

// Refund is an overpayment sent back.
type Refund struct {
	ID          string    `json:"id" example:"723411443412975711" validate:"required"`
	DocumentID  string    `json:"documentId" example:"723411443412975650" validate:"required"`
	AmountMinor int64     `json:"amountMinor" example:"800" validate:"required"`
	Currency    string    `json:"currency" example:"CZK" validate:"required"`
	RefundedOn  string    `json:"refundedOn" example:"2026-12-21" validate:"required"`
	ExternalRef string    `json:"externalRef" example:"tiskarnik:return:42" validate:"required"`
	CreatedAt   time.Time `json:"createdAt" validate:"required"`
}

// RefundCreditNote reports money the product sent back against a credit
// note (POST /documents/{id}/credit-note-refunds): a cancelled prepaid
// order (the credit note of its advance tax document), a partial refund
// (a partial credit note of the invoice). Evide pairs the outgoing
// transfer with the credit note, which is paid once refunded in full.
// What the transfer sent back beyond what the credit note still owes back
// is refunded as an overpayment of the credited document — only up to
// what that holds.
type RefundCreditNote struct {
	// AmountMinor is the whole outgoing transfer.
	AmountMinor int64  `json:"amountMinor" example:"36100" validate:"required,gt=0"`
	Currency    string `json:"currency" example:"CZK" validate:"required,iso4217"`
	// RefundedOn defaults to the day the bank booked it (else today).
	RefundedOn string `json:"refundedOn,omitempty" example:"2026-12-21" validate:"omitempty,datetime=2006-01-02"`
	// ExternalRef is the refund's id in the product; the same one twice is
	// the same refund.
	ExternalRef string `json:"externalRef" example:"tiskarnik:cancel:42" validate:"required,max=200"`
	// BankTransactionFioID is the Fio movement id of the outgoing transfer
	// that sent it back: Evide links the bank line now, or when its sync
	// brings it.
	BankTransactionFioID string `json:"bankTransactionFioId" example:"28016299123" validate:"required,numeric,max=20"`
	Note                 string `json:"note,omitempty" validate:"max=500"`
}

// CreditNoteRefund is a credit note's refund: the credit note's payment.
type CreditNoteRefund struct {
	ID         string `json:"id" example:"723411443412975722" validate:"required"`
	DocumentID string `json:"documentId" example:"723411443412975690" validate:"required"`
	// AmountMinor is what the credit note got of the transfer.
	AmountMinor int64     `json:"amountMinor" example:"36100" validate:"required"`
	Currency    string    `json:"currency" example:"CZK" validate:"required"`
	RefundedOn  string    `json:"refundedOn" example:"2026-12-21" validate:"required"`
	ExternalRef string    `json:"externalRef" example:"tiskarnik:cancel:42" validate:"required"`
	CreatedAt   time.Time `json:"createdAt" validate:"required"`
	// OverpaymentRefund is the rest of the transfer, refunded as an
	// overpayment of the credited document (absent: none).
	OverpaymentRefund *Refund `json:"overpaymentRefund,omitempty"`
}

// ValidateVATID checks an EU VAT ID in VIES (POST /vat-ids/validate).
type ValidateVATID struct {
	VATID string `json:"vatId" example:"DE811569869" validate:"required,max=40"`
}

// VATIDCheck is VIES's answer, kept by Evide as evidence.
type VATIDCheck struct {
	VATID     string    `json:"vatId" example:"DE811569869" validate:"required"`
	Valid     bool      `json:"valid" example:"true"`
	Name      string    `json:"name,omitempty" example:"Beispiel GmbH"`
	Address   string    `json:"address,omitempty" example:"Friedrichstraße 1, 10117 Berlin"`
	CheckedAt time.Time `json:"checkedAt" validate:"required"`
}

// FXRate is the ČNB rate valid on a date: Amount units of Currency cost
// Rate CZK.
type FXRate struct {
	Currency string `json:"currency" example:"EUR" validate:"required"`
	Date     string `json:"date" example:"2026-10-31" validate:"required"`
	// FixedOn is the day ČNB announced the rate: the last working day on
	// or before Date.
	FixedOn string `json:"fixedOn" example:"2026-10-30" validate:"required"`
	Rate    string `json:"rate" example:"24.315" validate:"required"`
	Amount  int    `json:"amount" example:"1" validate:"required"`
}
