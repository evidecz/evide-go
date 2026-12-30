package evide

import "time"

// VATRegistrationKind is one kind of the seller's VAT registration.
type VATRegistrationKind string

// The kinds of VAT registration.
const (
	VATPayer            VATRegistrationKind = "payer"             // plátce DPH
	VATIdentifiedPerson VATRegistrationKind = "identified_person" // identifikovaná osoba (§ 6g–6l ZDPH)
	VATOSS              VATRegistrationKind = "oss"               // the union OSS scheme
)

// Company is the organization's legal identity and VAT registrations: what
// a product needs to name the seller on documents it renders itself (a
// self-billed document names it as the customer) and to know whether the
// seller is a VAT payer on a date. Evide is the only source of it.
type Company struct {
	Name       string `json:"name" example:"Jetlio, s.r.o." validate:"required"`
	Street     string `json:"street" example:"Václavské náměstí 1"`
	City       string `json:"city" example:"Praha"`
	PostalCode string `json:"postalCode" example:"110 00"`
	Country    string `json:"country" example:"CZ" validate:"required"`
	// CompanyID is the IČO; VATID the DIČ ("" until the company has one).
	CompanyID string `json:"companyId" example:"09967231"`
	VATID     string `json:"vatId,omitempty" example:"CZ09967231"`
	// VATRegistrations are every registration, past and future, oldest
	// first.
	VATRegistrations []VATRegistration `json:"vatRegistrations" validate:"required"`
}

// VATRegistration is one registration: valid from From to To (both days
// inclusive, To empty = open-ended).
type VATRegistration struct {
	Kind VATRegistrationKind `json:"kind" example:"payer" validate:"required,oneof=payer identified_person oss"`
	From string              `json:"from" example:"2026-11-16" validate:"required"`
	To   string              `json:"to,omitempty" example:""`
}

// RegisteredOn reports whether a registration of that kind is valid on the
// day (YYYY-MM-DD in Europe/Prague, as every date of the API).
func (c Company) RegisteredOn(kind VATRegistrationKind, day time.Time) bool {
	d := day.Format(time.DateOnly)
	for _, r := range c.VATRegistrations {
		if r.Kind == kind && r.From <= d && (r.To == "" || d <= r.To) {
			return true
		}
	}
	return false
}
