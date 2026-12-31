package evide

// ReceivedVATMode is how the buyer treats a received document's VAT.
type ReceivedVATMode string

// The VAT modes of a received document.
const (
	// VATDeductible means the supplier charged Czech VAT and the buyer claims
	// it (nárok na odpočet).
	VATDeductible ReceivedVATMode = "deductible"
	// VATNoDeduction means there is no VAT to claim (the supplier is not a VAT payer, or
	// the buyer may not claim it).
	VATNoDeduction ReceivedVATMode = "no_deduction"
	// VATReverseCharge means the supplier charged none and the buyer accounts
	// for it (přenesená daňová povinnost).
	VATReverseCharge ReceivedVATMode = "reverse_charge"
)

// ReceivedKind is what a received document is.
type ReceivedKind string

// The kinds of received document.
const (
	ReceivedInvoice    ReceivedKind = "invoice"
	ReceivedCreditNote ReceivedKind = "credit_note"
)

// PushReceivedDocument hands Evide a document the organization received,
// or issued in its supplier's name (self-billing, § 28(10) ZDPH), that a
// product made: Evide keeps it with the other received documents, numbers
// it in the organization's series and exports it to the accountant (POST
// /received-documents). It is stored approved; its file is the original.
type PushReceivedDocument struct {
	Brand string `json:"brand" example:"tiskarnik" validate:"required,slug"`
	// ExternalRef is the product's id of the document: the same ref returns
	// the document stored before (200 instead of 201).
	ExternalRef string       `json:"externalRef" example:"tiskarnik:settlement:9202600012:self-billed" validate:"required,max=200"`
	Kind        ReceivedKind `json:"kind" example:"invoice" enums:"invoice,credit_note" validate:"required,oneof=invoice credit_note"`
	// SelfBilled: the organization issued it in the supplier's name on the
	// supplier's behalf ("Vystaveno zákazníkem").
	SelfBilled bool             `json:"selfBilled,omitempty" example:"true"`
	Supplier   ReceivedSupplier `json:"supplier" validate:"required"`
	// Number is the document's own number (the supplier's series; for a
	// self-billed one the series the product keeps for that supplier).
	Number string `json:"number" example:"9202600012" validate:"required,max=60"`
	// PrecedingNumber is the corrected document's number (credit note).
	PrecedingNumber string `json:"precedingNumber,omitempty" example:"9202600007" validate:"max=60"`
	IssueDate       string `json:"issueDate" example:"2026-11-23" validate:"required,datetime=2006-01-02"`
	// TaxPointDate is the DUZP, required for a VAT payer's document.
	TaxPointDate string `json:"taxPointDate,omitempty" example:"2026-11-22" validate:"omitempty,datetime=2006-01-02"`
	DueDate      string `json:"dueDate,omitempty" example:"2026-11-30" validate:"omitempty,datetime=2006-01-02"`
	Currency     string `json:"currency" example:"CZK" validate:"required,iso4217"`
	// TotalMinor is what the document is for, VAT included (negative for a
	// credit note).
	TotalMinor int64           `json:"totalMinor" example:"1210000"`
	VATMode    ReceivedVATMode `json:"vatMode" example:"deductible" enums:"deductible,no_deduction,reverse_charge" validate:"required,oneof=deductible no_deduction reverse_charge"`
	// VATLines are the base and VAT per Czech rate (21, 12, 0); required
	// for deductible, their sum is the total.
	VATLines []ReceivedVATLine `json:"vatLines,omitempty" validate:"max=3,dive"`
	// VariableSymbol and BankAccount (IBAN) are how the document is paid.
	VariableSymbol string `json:"variableSymbol,omitempty" example:"9202600012" validate:"omitempty,numeric,max=10"`
	BankAccount    string `json:"bankAccount,omitempty" example:"CZ6508000000192000145399" validate:"max=34"`
	Note           string `json:"note,omitempty" validate:"max=2000"`
	// PDF is the document itself (base64 in JSON), at most 10 MB (decoded;
	// 13 981 016 characters of base64).
	PDF []byte `json:"pdf" swaggertype:"string" format:"byte" maxLength:"13981016" example:"JVBERi0xLjcK" validate:"required,max=10485760"`
}

// ReceivedSupplier is who supplied (the document's seller).
type ReceivedSupplier struct {
	Name       string `json:"name" example:"Tiskárna U Lípy s.r.o." validate:"required,max=200"`
	Street     string `json:"street,omitempty" example:"Lipová 12" validate:"max=200"`
	City       string `json:"city,omitempty" example:"Brno" validate:"max=100"`
	PostalCode string `json:"postalCode,omitempty" example:"602 00" validate:"max=20"`
	Country    string `json:"country" example:"CZ" validate:"required,iso3166_1_alpha2"`
	CompanyID  string `json:"companyId,omitempty" example:"12345678" validate:"max=20"`
	VATID      string `json:"vatId,omitempty" example:"CZ12345678" validate:"max=20"`
	// VATPayer: the supplier is a VAT payer on the tax point.
	VATPayer bool `json:"vatPayer" example:"true"`
}

// ReceivedVATLine is one VAT rate's base and tax.
type ReceivedVATLine struct {
	RatePct   int   `json:"ratePct" example:"21" validate:"oneof=0 12 21"`
	BaseMinor int64 `json:"baseMinor" example:"1000000"`
	VATMinor  int64 `json:"vatMinor" example:"210000"`
}

// ReceivedRecord is a stored received document.
type ReceivedRecord struct {
	ID string `json:"id" example:"723411443412975700" validate:"required"`
	// Number is the organization's own number of it (DF26/0042).
	Number string `json:"number" example:"DF26/0042" validate:"required"`
	Status string `json:"status" example:"approved" validate:"required"`
}
