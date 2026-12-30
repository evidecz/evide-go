package evide

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// --- webhook endpoints (scope webhooks:manage) ---

// PageParams pages a list; zero values take the defaults.
type PageParams struct {
	// Cursor is the previous page's NextCursor.
	Cursor string
	// Limit is the page size (default 50, max 200).
	Limit int
}

func (p PageParams) query() url.Values {
	q := url.Values{}
	if p.Cursor != "" {
		q.Set("cursor", p.Cursor)
	}
	if p.Limit > 0 {
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	return q
}

// ListWebhookEndpoints lists the organization's endpoints, newest first.
func (c *Client) ListWebhookEndpoints(ctx context.Context, p PageParams, opts ...CallOption) (*WebhookEndpointList, error) {
	var out WebhookEndpointList
	_, err := c.do(ctx, http.MethodGet, "/webhook-endpoints", p.query(), nil, &out, opts)
	return ret(&out, err)
}

// CreateWebhookEndpoint subscribes a URL. The answer carries the signing
// secret, the only time it is shown: store it (webhook.NewVerifier).
// Retried safely under one Idempotency-Key (the IdempotencyKey option,
// or one made up per call).
func (c *Client) CreateWebhookEndpoint(ctx context.Context, in CreateWebhookEndpoint, opts ...CallOption) (*WebhookEndpointWithSecret, error) {
	var out WebhookEndpointWithSecret
	_, err := c.doH(ctx, http.MethodPost, "/webhook-endpoints", nil, in, &out, opts)
	return ret(&out, err)
}

// GetWebhookEndpoint returns one endpoint (never its secret).
func (c *Client) GetWebhookEndpoint(ctx context.Context, id string, opts ...CallOption) (*WebhookEndpoint, error) {
	var out WebhookEndpoint
	_, err := c.do(ctx, http.MethodGet, "/webhook-endpoints/"+url.PathEscape(id), nil, nil, &out, opts)
	return ret(&out, err)
}

// UpdateWebhookEndpoint changes an endpoint; nil members stay. Enabled
// switches it off and on (also after a 410 Gone stopped it).
func (c *Client) UpdateWebhookEndpoint(ctx context.Context, id string, in UpdateWebhookEndpoint, opts ...CallOption) (*WebhookEndpoint, error) {
	var out WebhookEndpoint
	_, err := c.do(ctx, http.MethodPatch, "/webhook-endpoints/"+url.PathEscape(id), nil, in, &out, opts)
	return ret(&out, err)
}

// DeleteWebhookEndpoint removes an endpoint and its delivery log.
func (c *Client) DeleteWebhookEndpoint(ctx context.Context, id string, opts ...CallOption) error {
	_, err := c.do(ctx, http.MethodDelete, "/webhook-endpoints/"+url.PathEscape(id), nil, nil, nil, opts)
	return err
}

// RotateWebhookSecret replaces the endpoint's secret and returns the new
// one (shown once). For overlap (0–7 days; 24 h when negative) Evide
// signs with both: verify with webhook.NewMultiVerifier([new, old]) until
// it ends. Retried safely under one Idempotency-Key.
func (c *Client) RotateWebhookSecret(ctx context.Context, id string, overlap time.Duration, opts ...CallOption) (*WebhookEndpointWithSecret, error) {
	in := RotateWebhookSecret{}
	if overlap >= 0 {
		secs := int(overlap / time.Second)
		in.OverlapSeconds = &secs
	}
	var out WebhookEndpointWithSecret
	_, err := c.doH(ctx, http.MethodPost, "/webhook-endpoints/"+url.PathEscape(id)+"/rotate-secret", nil, in, &out, opts)
	return ret(&out, err)
}

// TestWebhookEndpoint sends the endpoint a webhook.ping now and returns
// the delivery with the receiver's status (LastStatus) or error.
func (c *Client) TestWebhookEndpoint(ctx context.Context, id string, opts ...CallOption) (*WebhookDelivery, error) {
	var out WebhookDelivery
	_, err := c.doH(ctx, http.MethodPost, "/webhook-endpoints/"+url.PathEscape(id)+"/test", nil, nil, &out, opts)
	return ret(&out, err)
}

// ListWebhookDeliveries lists an endpoint's deliveries of the last 30
// days, newest first.
func (c *Client) ListWebhookDeliveries(ctx context.Context, endpointID string, p PageParams, opts ...CallOption) (*WebhookDeliveryList, error) {
	var out WebhookDeliveryList
	_, err := c.do(ctx, http.MethodGet, "/webhook-endpoints/"+url.PathEscape(endpointID)+"/deliveries", p.query(), nil, &out, opts)
	return ret(&out, err)
}

// ResendWebhookDelivery sends a delivery again, now: the same message
// (the same webhook-id and event id), as a new row of the delivery log.
func (c *Client) ResendWebhookDelivery(ctx context.Context, endpointID, deliveryID string, opts ...CallOption) (*WebhookDelivery, error) {
	var out WebhookDelivery
	_, err := c.doH(ctx, http.MethodPost,
		"/webhook-endpoints/"+url.PathEscape(endpointID)+"/deliveries/"+url.PathEscape(deliveryID)+"/resend", nil, nil, &out, opts)
	return ret(&out, err)
}

// --- events feed (scope events:read) ---

// EventsParams filters the events feed; zero values do not filter.
type EventsParams struct {
	// Since: events that occurred at or after.
	Since time.Time
	// Type is one event type.
	Type EventType
	PageParams
}

// ListEvents returns one page of the events feed (the last 30 days,
// newest first).
func (c *Client) ListEvents(ctx context.Context, p EventsParams, opts ...CallOption) (*EventList, error) {
	q := p.query()
	if !p.Since.IsZero() {
		q.Set("since", p.Since.Format(time.RFC3339))
	}
	if p.Type != "" {
		q.Set("type", string(p.Type))
	}
	var out EventList
	_, err := c.do(ctx, http.MethodGet, "/events", q, nil, &out, opts)
	return ret(&out, err)
}

// GetEvent returns one event of the last 30 days (evt_…).
func (c *Client) GetEvent(ctx context.Context, id string, opts ...CallOption) (*Event, error) {
	var out Event
	_, err := c.do(ctx, http.MethodGet, "/events/"+url.PathEscape(id), nil, nil, &out, opts)
	return ret(&out, err)
}

// --- audit trail (scope audit:read) ---

// ListAuditRecords returns one page of the organization's audit trail,
// newest first. The trail holds members' e-mails and actions on every
// brand: a key needs audit:read.
func (c *Client) ListAuditRecords(ctx context.Context, p PageParams, opts ...CallOption) (*AuditRecordList, error) {
	var out AuditRecordList
	_, err := c.do(ctx, http.MethodGet, "/org/audit", p.query(), nil, &out, opts)
	return ret(&out, err)
}
