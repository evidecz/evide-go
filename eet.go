package evide

import "time"

// RecordEETSale reports one contact payment for EET 2.0 (POST /eet/sales):
// Evide signs it, sends it to the Financial Administration (FS) within
// the organization's limit, resends it until FS confirms it and keeps the
// POK. Amounts are haléře in CZK. The product decides that the payment was
// a contact payment and how its business maps to the prepaid fields;
// Evide checks the arithmetic, the number series and FS's rules.
//
// Idempotent by IdempotencyKey: the same request again is 200 with the
// same sale; another request under the key is 409 IDEMPOTENCY_KEY_REUSED.
// Retry with the same key until a 2xx or a 4xx answer.
type RecordEETSale struct {
	IdempotencyKey string `json:"idempotencyKey" example:"s13:receipt:12345" validate:"required,max=200"`
	// Register is the register's code (id_pokl) as configured in Evide;
	// it selects the evidence unit too.
	Register string `json:"register" example:"POKLADNA1" validate:"required,max=20"`
	// ReceiptNumber is porad_cis, the product's own receipt number:
	// required for a register numbered by the client, forbidden for one
	// Evide numbers.
	ReceiptNumber string `json:"receiptNumber,omitempty" example:"12345" validate:"omitempty,max=25"`
	// SoldAt is dat_trzby, when the payment was received (RFC 3339 with
	// an offset).
	SoldAt time.Time `json:"soldAt" example:"2027-02-05T14:03:22+01:00" validate:"required"`
	// Total is celk_trzba, ≠ 0: positive a sale, negative a return or a
	// correction. Omitted with a storno reference: the rest of the sale.
	Total *int64 `json:"total,omitempty" example:"105000"`
	// PrepaidLoad is urceno_cerp_zuct, the part of Total paid for later
	// drawdown (credit top-up, value voucher); PrepaidDrawdown is
	// cerp_zuct, the part paid from it. Leave them out (null) when not
	// applicable: 0 is refused (FS takes no 0 for such a field). Each has
	// Total's sign and is at most Total.
	PrepaidLoad     *int64 `json:"prepaidLoad,omitempty" example:"100000"`
	PrepaidDrawdown *int64 `json:"prepaidDrawdown,omitempty"`
	// StornoOf (the sale's Evide id) or StornoOfKey (its idempotency key),
	// at most one: the sale this negative record reverses. Amounts default
	// to what is left of it; a storno of a sale without a POK is held until
	// the sale has one.
	StornoOf    string `json:"stornoOf,omitempty" example:"723411443412976000" validate:"omitempty,numeric,max=20"`
	StornoOfKey string `json:"stornoOfKey,omitempty" example:"s13:receipt:12345" validate:"omitempty,max=200"`
	// Reason is required for a negative total: refund (money returned in
	// person) or correction.
	Reason EETReason `json:"reason,omitempty" example:"refund" enums:"refund,correction" validate:"omitempty,oneof=refund correction"`
	// Note is shown in Evide, never sent to FS.
	Note string `json:"note,omitempty" example:"Účtenka 12345" validate:"omitempty,max=200"`
	// DelegatedBy is the EIČ of the taxpayer who delegated the recording
	// to this organization (§ 10 ZoET, eic_poverujiciho); MultipleTaxpayers
	// marks a sale owed to several taxpayers (povereni_vice_popl). Leave
	// them out for the organization's own sales. A storno takes its sale's.
	DelegatedBy       string `json:"delegatedBy,omitempty" example:"CZ1212121218" validate:"omitempty,max=12"`
	MultipleTaxpayers bool   `json:"multipleTaxpayers,omitempty" example:"false"`
}

// EETReason is why a negative record is recorded.
type EETReason string

// The reasons of a negative record.
const (
	EETReasonRefund     EETReason = "refund"
	EETReasonCorrection EETReason = "correction"
)

// EETSaleStatus is where a recorded sale stands.
type EETSaleStatus string

// The states of a recorded sale.
const (
	// EETPending means no answer from FS yet; Evide keeps resending.
	EETPending EETSaleStatus = "pending"
	// EETSending is being sent right now.
	EETSending EETSaleStatus = "sending"
	// EETHeld is a storno waiting for its sale's POK.
	EETHeld EETSaleStatus = "held"
	// EETConfirmed means FS recorded it and gave the POK.
	EETConfirmed EETSaleStatus = "confirmed"
	// EETVerified means verification mode: FS checked it and recorded nothing.
	EETVerified EETSaleStatus = "verified"
	// EETError means FS refused the data; a person in Evide must act.
	EETError EETSaleStatus = "error"
	// EETWithdrawn means a person stopped it in Evide (e.g. recorded in MOJE
	// eet instead).
	EETWithdrawn EETSaleStatus = "withdrawn"
)

// EETSale is a record of a sale (or a negative one) and its state with FS.
type EETSale struct {
	ID     string        `json:"id" example:"723411443412976000" validate:"required"`
	Status EETSaleStatus `json:"status" example:"confirmed" enums:"pending,sending,held,confirmed,verified,error,withdrawn" validate:"required"`
	// POK is FS's confirmation code (fik); null until confirmed.
	POK *string `json:"pok" example:"a1b2c3d4-0000-4000-8000-000000000001-ff"`
	// Kind: sale, or storno (negative).
	Kind string `json:"kind" example:"sale" enums:"sale,storno" validate:"required"`
	// Source: api (reported by a product) or payment (a payment a person
	// marked in person in Evide).
	Source         string `json:"source" example:"api" enums:"api,payment" validate:"required"`
	IdempotencyKey string `json:"idempotencyKey,omitempty" example:"s13:receipt:12345"`
	Register       string `json:"register" example:"POKLADNA1" validate:"required"`
	PremisesID     int64  `json:"premisesId" example:"11" validate:"required"`
	// ReceiptNumber is porad_cis as sent.
	ReceiptNumber string    `json:"receiptNumber" example:"12345" validate:"required"`
	SoldAt        time.Time `json:"soldAt" example:"2027-02-05T14:03:22+01:00" validate:"required"`
	Total         int64     `json:"total" example:"105000" validate:"required"`
	// PrepaidLoad and PrepaidDrawdown as sent; null = not sent.
	PrepaidLoad     *int64  `json:"prepaidLoad" example:"100000"`
	PrepaidDrawdown *int64  `json:"prepaidDrawdown"`
	StornoOf        *string `json:"stornoOf" example:"723411443412975999"`
	Reason          string  `json:"reason,omitempty" example:"refund" enums:"refund,correction"`
	Note            string  `json:"note,omitempty" example:"Účtenka 12345"`
	// Environment: production or playground; Verification: nothing is
	// recorded (the launch check).
	Environment  string `json:"environment" example:"production" enums:"production,playground" validate:"required"`
	Verification bool   `json:"verification" example:"false"`
	// Late: sold more than 48 h before it was reported (recorded anyway).
	Late bool `json:"late" example:"false"`
	// DelaySeconds is how long after SoldAt the first attempt left; Delayed:
	// later than 2 minutes (§ 16: the first attempt is due at the sale).
	DelaySeconds *int64 `json:"delaySeconds,omitempty" example:"1"`
	Delayed      bool   `json:"delayed" example:"false"`
	// DelegatedBy and MultipleTaxpayers: as posted (or the sale's, for a
	// storno).
	DelegatedBy       string `json:"delegatedBy,omitempty" example:"CZ1212121218"`
	MultipleTaxpayers bool   `json:"multipleTaxpayers,omitempty" example:"false"`
	// DeadlineAt is 48 h after SoldAt: § 20's limit for a late record.
	DeadlineAt time.Time `json:"deadlineAt" example:"2027-02-07T14:03:22+01:00" validate:"required"`
	// Attempts made to send it.
	Attempts int `json:"attempts" example:"1"`
	// LastError: why it is not confirmed yet (FS's code, when FS answered).
	LastError *EETSaleError `json:"lastError"`
	// Warnings FS returned with a confirmation (e.g. 6: an unknown
	// evidence unit).
	Warnings    []EETWarning `json:"warnings" validate:"required"`
	ConfirmedAt *time.Time   `json:"confirmedAt,omitempty"`
	CreatedAt   time.Time    `json:"createdAt" validate:"required"`
	// Remaining is what is left of a sale to reverse (sales only): its
	// total and prepaid parts less its stornos (all but rejected or
	// withdrawn ones, held included). Absent for a storno.
	Remaining *EETRemaining `json:"remaining,omitempty"`
	// TimeoutMs (the organization's response limit) and ElapsedMs (the
	// time spent sending within this request): only in the answer to
	// POST /eet/sales that recorded it.
	TimeoutMs *int   `json:"timeoutMs,omitempty" example:"2000"`
	ElapsedMs *int64 `json:"elapsedMs,omitempty" example:"412"`
}

// EETRemaining is what is left of a sale (haléře, positive; a part null
// when the sale has none).
type EETRemaining struct {
	Total           int64  `json:"total" example:"50000"`
	PrepaidLoad     *int64 `json:"prepaidLoad" example:"40000"`
	PrepaidDrawdown *int64 `json:"prepaidDrawdown"`
}

// EETSaleError is why a sale is not confirmed.
type EETSaleError struct {
	// Code is FS's error code; absent when FS did not answer.
	Code    *int   `json:"code,omitempty" example:"-1"`
	Message string `json:"message" example:"no response: timeout" validate:"required"`
}

// EETWarning is a check FS reported with a confirmation.
type EETWarning struct {
	Code    int    `json:"code" example:"6" validate:"required"`
	Message string `json:"message" validate:"required"`
}

// EETSaleList is a page of sales, newest first; NextCursor fetches the
// next page.
type EETSaleList struct {
	Sales      []EETSale `json:"sales" validate:"required"`
	NextCursor string    `json:"nextCursor,omitempty" example:"723411443412975000"`
}

// EETStatus is the organization's EET state: the setup, its registers and
// what needs a person.
type EETStatus struct {
	Enabled      bool   `json:"enabled" example:"true"`
	Environment  string `json:"environment" example:"production" enums:"production,playground" validate:"required"`
	Verification bool   `json:"verification" example:"false"`
	// StartAt: payments marked in person in Evide before it are not
	// recorded (a register has its own start).
	StartAt     *time.Time      `json:"startAt,omitempty"`
	Registers   []EETRegister   `json:"registers" validate:"required"`
	Certificate *EETCertificate `json:"certificate,omitempty"`
	Waiting     int             `json:"waiting" example:"0"`
	Rejected    int             `json:"rejected" example:"0"`
	Problems    []EETProblem    `json:"problems" validate:"required"`
}

// EETRegister is a register sales can be reported on.
type EETRegister struct {
	Code       string `json:"code" example:"POKLADNA1" validate:"required"`
	Name       string `json:"name,omitempty" example:"Recepce"`
	PremisesID int64  `json:"premisesId" example:"11" validate:"required"`
	// Numbering: client (the product sends its receipt number) or evide
	// (Evide numbers the receipts).
	Numbering string `json:"numbering" example:"client" enums:"client,evide" validate:"required"`
	// NumbersRepeatDaily: receipt numbers may restart every Prague day (a
	// number is unique per day on the register); otherwise never repeat.
	NumbersRepeatDaily bool       `json:"numbersRepeatDaily,omitempty" example:"false"`
	StartAt            *time.Time `json:"startAt,omitempty"`
}

// EETCertificate describes the stored certificate (never the key).
type EETCertificate struct {
	Subject  string    `json:"subject" example:"CZ8551015704" validate:"required"`
	NotAfter time.Time `json:"notAfter" validate:"required"`
}

// EETProblem is something that needs a person. Code: not_recording,
// no_certificate, certificate_invalid, certificate_expired,
// certificate_expiring, certificate_eic_mismatch, rejected, waiting,
// overdue.
type EETProblem struct {
	Code   string     `json:"code" example:"certificate_expiring" validate:"required"`
	Count  int        `json:"count,omitempty" example:"20"`
	Date   *time.Time `json:"date,omitempty"`
	Detail string     `json:"detail,omitempty"`
}
