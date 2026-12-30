package evide

import "time"

// ReportRemittance reports one bank transfer by which a payer pays us for
// many documents and deducts its own (POST /remittances): a carrier's
// cash-on-delivery payout less its invoice, a marketplace's settlement.
// Reporting a payer's payouts makes the report decide what its documents
// ask: before one they await the settlement, then we pay the difference or
// the payer sends it.
// Evide finds the transfer among the bank lines (Reference as its
// variable symbol, the exact TotalMinor, the payer) and makes it the
// evidence of each item's payment; the deductions settle the payer's
// received documents. Idempotent by ExternalRef: the same report again is
// 200 with the first; other contents under the ref are 409.
type ReportRemittance struct {
	// ExternalRef is the remittance's id in the product (e.g. the carrier's
	// invoice number it pays under).
	ExternalRef string `json:"externalRef" example:"packeta:invoice:6010491027" validate:"required,max=200"`
	// Payer: its company ID is needed when it deducts its documents.
	Payer RemittancePayer `json:"payer"`
	// Reference is the variable symbol the payer sends it under.
	Reference string `json:"reference" example:"6010491027" validate:"required,max=40"`
	Currency  string `json:"currency" example:"CZK" validate:"required,iso4217"`
	// TotalMinor = Σ items − Σ deductions: positive the payer sends it,
	// negative we pay it, zero no transfer (settled at once).
	TotalMinor int64 `json:"totalMinor" example:"178692"`
	// Items: the documents it paid (none: only the payer's documents to
	// pay, e.g. a carrier's invoice without cash on delivery).
	Items      []RemittanceItemReport     `json:"items,omitempty" validate:"max=500,dive"`
	Deductions []RemittanceDeductionInput `json:"deductions,omitempty" validate:"max=20,dive"`
}

// RemittancePayer identifies the payer by its account and/or its company
// ID (IČO).
type RemittancePayer struct {
	Account   string `json:"account,omitempty" example:"2534330118/2600" validate:"omitempty,max=40"`
	CompanyID string `json:"companyId,omitempty" example:"28408306" validate:"omitempty,numeric,max=12"`
}

// RemittanceItemReport is a document the transfer paid: by its Evide id
// or its external ref, and AmountMinor the transfer carries for it (cash on
// delivery collected in whole units may differ from the payment by less
// than one unit). PaymentRef names the payment the product reported for
// it; without one, the document's single reported payment no transfer
// evidences yet is taken, else Evide records the payment (dated by the
// transfer).
type RemittanceItemReport struct {
	DocumentID          string `json:"documentId,omitempty" example:"723411443412975650" validate:"omitempty,numeric,max=20"`
	DocumentExternalRef string `json:"documentExternalRef,omitempty" example:"order:25532191" validate:"omitempty,max=200"`
	AmountMinor         int64  `json:"amountMinor" example:"207600" validate:"required,gt=0"`
	PaymentRef          string `json:"paymentRef,omitempty" example:"tiskarnik:order:25532191:paid:207600" validate:"omitempty,max=200"`
}

// RemittanceDeductionInput is a document of the payer's it set off.
type RemittanceDeductionInput struct {
	Number      string `json:"number" example:"6010491027" validate:"required,max=60"`
	AmountMinor int64  `json:"amountMinor" example:"28908" validate:"required,gt=0"`
}

// Remittance is a reported remittance and how matching went.
type Remittance struct {
	ID          string `json:"id" example:"723411443412975800" validate:"required"`
	ExternalRef string `json:"externalRef" validate:"required"`
	// Status: reported (waiting for its bank line), matched, mismatch (a
	// person looks at it), withdrawn (a person took it back: report it
	// corrected under the same ref).
	Status string `json:"status" example:"matched" enums:"reported,matched,mismatch,withdrawn" validate:"required"`
	// Reason why it is not matched: no_line, ambiguous_line, line_filed,
	// document, payment_taken.
	Reason     string     `json:"reason,omitempty" example:"no_line"`
	Currency   string     `json:"currency" validate:"required"`
	TotalMinor int64      `json:"totalMinor" validate:"required"`
	MatchedAt  *time.Time `json:"matchedAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt" validate:"required"`
}
