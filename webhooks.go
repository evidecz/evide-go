package evide

import "time"

// WebhookFeed is what an endpoint receives: the product events v1
// (EventDocumentIssued, …: Event envelopes) or, for internal
// integrations, the organization's audit log. Open: accept unknown values.
type WebhookFeed string

// The webhook feeds.
const (
	WebhookFeedProduct WebhookFeed = "product"
	// WebhookFeedAudit carries audit records (members' e-mails and
	// actions): creating one needs audit:read besides webhooks:manage.
	WebhookFeedAudit WebhookFeed = "audit"
)

// WebhookDisabledReason says why an endpoint is switched off. Open.
type WebhookDisabledReason string

const (
	// WebhookDisabledManual means a person or a PATCH switched it off.
	WebhookDisabledManual WebhookDisabledReason = "manual"
	// WebhookDisabledGone means the receiver answered 410 Gone; Evide stopped
	// delivering and told the organization's owners. PATCH enabled: true
	// to start again.
	WebhookDisabledGone WebhookDisabledReason = "gone"
)

// WebhookEndpoint is a URL Evide delivers events to (never its secret).
type WebhookEndpoint struct {
	ID  string `json:"id" example:"723411443412975621" validate:"required"`
	URL string `json:"url" example:"https://example.com/webhooks/evide" validate:"required"`
	// Feed is fixed at creation.
	Feed WebhookFeed `json:"feed" example:"product" enums:"product,audit" validate:"required"`
	// EventPrefixes filter the event types: "document." takes every
	// document event, "eet.sale.confirmed" one type, "*" all of the feed's
	// (EET events only to an endpoint whose prefixes start with "eet.").
	EventPrefixes []string `json:"eventPrefixes" example:"document.,payment.received" validate:"required"`
	// Brands narrow a product endpoint to these brands' events (the
	// organization's own events, eet.*, have no brand and then do not
	// come); empty = every brand.
	Brands      []string `json:"brands" example:"tiskarnik" validate:"required"`
	Description string   `json:"description,omitempty" example:"Tiskárník production"`
	// Enabled is false when switched off (DisabledReason says why): no
	// deliveries until it is on again; the events feed has what it missed.
	Enabled        bool                  `json:"enabled" example:"true"`
	DisabledReason WebhookDisabledReason `json:"disabledReason,omitempty" example:"gone" enums:"manual,gone"`
	DisabledAt     *time.Time            `json:"disabledAt,omitempty" example:"2027-02-05T14:03:22Z"`
	// PayloadVersion is the Event.Version the endpoint receives, pinned at
	// creation (1).
	PayloadVersion int `json:"payloadVersion" example:"1" validate:"required"`
	// PreviousSecretExpiresAt: after a rotation, deliveries carry a second
	// signature by the previous secret until then.
	PreviousSecretExpiresAt *time.Time `json:"previousSecretExpiresAt,omitempty" example:"2027-02-06T14:03:22Z"`
	SecretRotatedAt         *time.Time `json:"secretRotatedAt,omitempty" example:"2027-02-05T14:03:22Z"`
	// KeyLimit is present on an endpoint created or changed over the API:
	// it delivers only the product events the key(s) could read through
	// the API (as the events feed): absent = no such limit (made in Evide).
	KeyLimit  *WebhookKeyLimit `json:"keyLimit,omitempty"`
	CreatedAt time.Time        `json:"createdAt" example:"2027-02-01T09:00:00Z" validate:"required"`
}

// WebhookKeyLimit is what a key-limited endpoint may deliver: EET events
// with eetRead; document and payment events with documentsRead, of brands
// (and of no brand).
type WebhookKeyLimit struct {
	EETRead       bool     `json:"eetRead" example:"true"`
	DocumentsRead bool     `json:"documentsRead" example:"true"`
	Brands        []string `json:"brands" example:"tiskarnik" validate:"required"`
}

// WebhookEndpointWithSecret is an endpoint with its signing secret: the
// answer to a creation and to a rotation, the only times it is shown.
type WebhookEndpointWithSecret struct {
	WebhookEndpoint
	// Secret is the whsec_ Standard Webhooks secret: verify deliveries with
	// it (sdk/webhook). Store it; it is never shown again: an
	// Idempotency-Key replay of this answer has it null (SecretShown
	// false). Lost it? Rotate again.
	Secret *string `json:"secret" example:"whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw"`
	// SecretShown is true in the answer that made the secret, false in a
	// replay of it (the secret is never stored for replay).
	SecretShown bool `json:"secretShown" example:"true"`
}

// WebhookEndpointList is a page of the organization's endpoints, newest
// first.
type WebhookEndpointList struct {
	Endpoints  []WebhookEndpoint `json:"endpoints" validate:"required"`
	NextCursor string            `json:"nextCursor,omitempty" example:"723411443412975000"`
}

// CreateWebhookEndpoint subscribes a URL (POST /webhook-endpoints). The URL
// must be https:// on a public address.
type CreateWebhookEndpoint struct {
	URL string `json:"url" example:"https://example.com/webhooks/evide" validate:"required,max=2048"`
	// Feed defaults to product.
	Feed WebhookFeed `json:"feed,omitempty" example:"product" enums:"product,audit" validate:"omitempty,oneof=product audit"`
	// EventPrefixes default to ["*"].
	EventPrefixes []string `json:"eventPrefixes,omitempty" example:"document.,payment.received" validate:"max=50,dive,min=1,max=100"`
	// Brands (keys) narrow a product endpoint; default every brand the key
	// acts for. A key with brands may name only its own.
	Brands      []string `json:"brands,omitempty" example:"tiskarnik" validate:"max=50,dive,min=1,max=100"`
	Description string   `json:"description,omitempty" example:"Tiskárník production" validate:"max=200"`
}

// UpdateWebhookEndpoint changes an endpoint (PATCH); absent members stay.
// The feed and the payload version never change: create another endpoint.
type UpdateWebhookEndpoint struct {
	URL           *string   `json:"url,omitempty" example:"https://example.com/webhooks/evide" validate:"omitempty,max=2048"`
	EventPrefixes *[]string `json:"eventPrefixes,omitempty" example:"document." validate:"omitempty,min=1,max=50,dive,min=1,max=100"`
	Brands        *[]string `json:"brands,omitempty" example:"tiskarnik" validate:"omitempty,max=50,dive,min=1,max=100"`
	Description   *string   `json:"description,omitempty" example:"Tiskárník staging" validate:"omitempty,max=200"`
	// Enabled false switches the endpoint off (its queued deliveries are
	// given up); true switches it on again, also after a 410.
	Enabled *bool `json:"enabled,omitempty" example:"true"`
}

// RotateWebhookSecret replaces an endpoint's signing secret (POST
// /webhook-endpoints/{id}/rotate-secret).
type RotateWebhookSecret struct {
	// OverlapSeconds is how long the previous secret keeps signing beside
	// the new one (a second v1 signature in webhook-signature), 0–604800
	// (7 days); absent = 86400 (24 h). 0 drops it at once.
	OverlapSeconds *int `json:"overlapSeconds,omitempty" example:"86400" validate:"omitempty,min=0,max=604800"`
}

// WebhookDeliveryStatus is a delivery's state. Open.
type WebhookDeliveryStatus string

// The delivery states.
const (
	WebhookDeliveryPending   WebhookDeliveryStatus = "pending"
	WebhookDeliveryDelivered WebhookDeliveryStatus = "delivered"
	WebhookDeliveryFailed    WebhookDeliveryStatus = "failed"
)

// WebhookDelivery is one event sent (or being sent) to an endpoint.
type WebhookDelivery struct {
	// ID is the delivery's id; the webhook-id header is "msg_" + ID, or
	// for a resend "msg_" + ResendOf (the same message).
	ID        string `json:"id" example:"723411443412975622" validate:"required"`
	EventType string `json:"eventType" example:"document.paid" validate:"required"`
	// EventID is the product event's id (Event.ID, GET /events/{id});
	// absent for audit records and test events.
	EventID  string                `json:"eventId,omitempty" example:"evt_723411443412975800"`
	Status   WebhookDeliveryStatus `json:"status" example:"delivered" enums:"pending,delivered,failed" validate:"required"`
	Attempts int                   `json:"attempts" example:"1"`
	// LastStatus is the receiver's HTTP status at the last attempt.
	LastStatus    int        `json:"lastStatus,omitempty" example:"204"`
	LastError     string     `json:"lastError,omitempty" example:"receiver answered 500"`
	LastAttemptAt *time.Time `json:"lastAttemptAt,omitempty" example:"2027-02-05T14:03:23Z"`
	// NextAttemptAt is when a pending delivery is tried again.
	NextAttemptAt *time.Time `json:"nextAttemptAt,omitempty" example:"2027-02-05T14:08:23Z"`
	DeliveredAt   *time.Time `json:"deliveredAt,omitempty" example:"2027-02-05T14:03:23Z"`
	// ResendOf is the first delivery of the message this one repeats.
	ResendOf  string    `json:"resendOf,omitempty" example:"723411443412975600"`
	CreatedAt time.Time `json:"createdAt" example:"2027-02-05T14:03:22Z" validate:"required"`
}

// WebhookDeliveryList is a page of an endpoint's deliveries of the last
// 30 days, newest first.
type WebhookDeliveryList struct {
	Deliveries []WebhookDelivery `json:"deliveries" validate:"required"`
	NextCursor string            `json:"nextCursor,omitempty" example:"723411443412975000"`
}

// EventList is a page of the events feed, newest first.
type EventList struct {
	Events     []Event `json:"events" validate:"required"`
	NextCursor string  `json:"nextCursor,omitempty" example:"723411443412975000"`
}

// WebhookPingEvent is the data of EventWebhookPing, the test event an
// endpoint is sent on request (never in the events feed).
type WebhookPingEvent struct {
	EndpointID string `json:"endpointId" example:"723411443412975621" validate:"required"`
	Message    string `json:"message" example:"Test event from Evide." validate:"required"`
}
