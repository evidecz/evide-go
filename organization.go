package evide

import "time"

// Organization is the key's organization (GET /org).
type Organization struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
	// Modules are the organization's enabled modules (invoicing, received,
	// bank, accounting, eet).
	Modules []string `json:"modules"`
	// Sandbox: a test organization (its keys start with ak_test_). EET
	// goes to FS's playground under FS's test certificate (an answer may
	// carry warning 6), documents are not valid and never leave the
	// organization, there is no bank sync and no payment orders. Every
	// route answers as in a real organization; see "Sandbox and going
	// live" in the API guide.
	Sandbox bool `json:"sandbox"`
	// SandboxOf is the real organization a sandbox was created next to.
	SandboxOf string `json:"sandboxOf,omitempty"`
	// APIKey is the key that called (GET /api/v1/org only): its name,
	// scopes, brands and expiry, so an integration can check its own
	// setup at start-up.
	APIKey *APIKeyInfo `json:"apiKey,omitempty"`
}

// APIKeyInfo is the calling API key as GET /org shows it: never the key
// itself, only its display prefix.
type APIKeyInfo struct {
	// Name is the key's name in Evide (Settings › API keys).
	Name string `json:"name" example:"Bookitive production" validate:"required"`
	// DisplayPrefix is the start of the key, to recognise it
	// ("ak_test_…" for a sandbox's).
	DisplayPrefix string `json:"displayPrefix" example:"ak_test_3fK9aB2…" validate:"required"`
	// Scopes are what the key may do (Authentication and scopes in the
	// API guide); a scope Evide adds later may appear.
	Scopes []string `json:"scopes" example:"eet:write,eet:read" validate:"required"`
	// Brands are the brands the key acts for (empty: organization-wide
	// scopes only).
	Brands []APIKeyBrand `json:"brands" validate:"required"`
	// ExpiresAt: the key answers 401 from then on (absent = never).
	ExpiresAt *time.Time `json:"expiresAt,omitempty" example:"2027-06-30T22:00:00Z"`
	// Test: a sandbox organization's key (ak_test_).
	Test bool `json:"test" example:"true" validate:"required"`
}

// APIKeyBrand is a brand an API key acts for.
type APIKeyBrand struct {
	ID string `json:"id" example:"723411443412975632" validate:"required"`
	// Key is the brand's key, what documents name it by (brand).
	Key string `json:"key" example:"jetlio" validate:"required"`
}

// ResetSandbox confirms a sandbox reset (POST /sandbox/reset): the
// organization's name, typed again (GET /org's name; spaces around it do
// not matter).
type ResetSandbox struct {
	ConfirmName string `json:"confirmName" example:"Acme – testovací" validate:"required,max=200"`
}

// SandboxReset is what a sandbox reset deleted.
type SandboxReset struct {
	Documents        int64 `json:"documents" example:"12" validate:"required"`
	EETRecords       int64 `json:"eetRecords" example:"40" validate:"required"`
	BankTransactions int64 `json:"bankTransactions" example:"5" validate:"required"`
	Customers        int64 `json:"customers" example:"3" validate:"required"`
}
