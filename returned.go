package evide

import (
	"strings"
	"time"
)

// ReportReturnedPayment reports money a customer sent and got back in
// full before anything was supplied or any document issued (POST
// /bank/returned-payments): an order paid by transfer and cancelled
// before its advance or invoice, the whole amount sent back from the same
// account. Evide pairs the incoming and the outgoing bank line with each
// other as "a payment returned without a document" — no document is
// issued, nothing is booked on one. Each line is linked now, or when the
// bank sync brings it. Idempotent by ExternalRef: the same body again is
// 200 with the stored return; another body under the ref is 409
// IDEMPOTENCY_KEY_REUSED.
type ReportReturnedPayment struct {
	// IncomingFioID is the Fio movement id of the customer's transfer.
	IncomingFioID string `json:"incomingFioId" example:"28020222335" validate:"required,numeric,max=20"`
	// OutgoingFioID is the Fio movement id of the transfer that sent it
	// back, from the same account.
	OutgoingFioID string `json:"outgoingFioId" example:"28020244494" validate:"required,numeric,max=20"`
	// AmountMinor: both movements, exactly (a return is whole).
	AmountMinor int64  `json:"amountMinor" example:"25600" validate:"required,gt=0"`
	Currency    string `json:"currency" example:"CZK" validate:"required,iso4217"`
	// ExternalRef is the return's id in the product; the same one twice is
	// the same return.
	ExternalRef string `json:"externalRef" example:"tiskarnik:return:7692721153" validate:"required,max=200"`
	Note        string `json:"note,omitempty" example:"Objednávka zrušena před vystavením dokladu" validate:"max=500"`
}

// Normalize upper-cases the currency and trims the ref and the note, as
// the server does before it validates ("czk" is CZK).
func (r *ReportReturnedPayment) Normalize() {
	r.Currency = strings.ToUpper(strings.TrimSpace(r.Currency))
	r.ExternalRef = strings.TrimSpace(r.ExternalRef)
	r.Note = strings.TrimSpace(r.Note)
}

// Returned payment statuses.
const (
	// ReturnedReported: a movement is not in Evide yet; the one that is
	// is paired already, the other is linked when the bank sync brings it.
	ReturnedReported = "reported"
	// ReturnedLinked: both bank lines are paired with each other.
	ReturnedLinked = "linked"
	// ReturnedWithdrawn: a person in Evide took it back (its lines are
	// unpaired again); report it corrected under the same ref.
	ReturnedWithdrawn = "withdrawn"
)

// ReturnedPayment is a reported return and how far its lines are.
type ReturnedPayment struct {
	ID          string `json:"id" example:"723411443412975800" validate:"required"`
	ExternalRef string `json:"externalRef" example:"tiskarnik:return:7692721153" validate:"required"`
	// Status: reported (a movement not synced yet), linked (both lines
	// paired), withdrawn (a person took it back).
	Status        string `json:"status" example:"linked" enums:"reported,linked,withdrawn" validate:"required"`
	IncomingFioID string `json:"incomingFioId" example:"28020222335" validate:"required"`
	OutgoingFioID string `json:"outgoingFioId" example:"28020244494" validate:"required"`
	// IncomingLinked and OutgoingLinked: the bank line of that movement is
	// in Evide and paired.
	IncomingLinked bool       `json:"incomingLinked" example:"true" validate:"required"`
	OutgoingLinked bool       `json:"outgoingLinked" example:"true" validate:"required"`
	AmountMinor    int64      `json:"amountMinor" example:"25600" validate:"required"`
	Currency       string     `json:"currency" example:"CZK" validate:"required"`
	Note           string     `json:"note,omitempty"`
	LinkedAt       *time.Time `json:"linkedAt,omitempty"`
	CreatedAt      time.Time  `json:"createdAt" validate:"required"`
}
