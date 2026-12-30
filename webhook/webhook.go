// Package webhook verifies and decodes the events Evide sends to a
// product's webhook endpoint. Deliveries are signed per Standard Webhooks
// (https://www.standardwebhooks.com): HMAC-SHA256 over
// "{webhook-id}.{webhook-timestamp}.{body}" with the endpoint's whsec_
// secret, sent in the webhook-signature header. During a secret rotation
// the header carries two signatures (the new and the previous secret);
// NewMultiVerifier accepts either.
//
//	func handle(w http.ResponseWriter, r *http.Request) {
//		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
//		ev, err := verifier.Verify(r.Header, body)
//		if err != nil {
//			http.Error(w, "bad signature", http.StatusUnauthorized)
//			return
//		}
//		switch ev.Type {
//		case evide.EventDocumentPaid:
//			var data evide.PaymentEvent
//			_ = ev.Decode(&data)
//			…
//		}
//		w.WriteHeader(http.StatusNoContent)
//	}
//
// Evide retries a delivery that is not answered 2xx, so the same event
// can arrive more than once and out of order: deduplicate on Event.ID and
// let the document's status, not the arrival order, decide.
package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	evide "github.com/evidecz/evide-go"
)

// The Standard Webhooks headers.
const (
	HeaderID        = "webhook-id"
	HeaderTimestamp = "webhook-timestamp"
	HeaderSignature = "webhook-signature"
)

// DefaultTolerance is how far a delivery's timestamp may be from now: an
// older (or future) one is refused as a possible replay.
const DefaultTolerance = 5 * time.Minute

var (
	// ErrMissingHeaders means a webhook header is absent.
	ErrMissingHeaders = errors.New("webhook: missing webhook-id, webhook-timestamp or webhook-signature")
	// ErrBadTimestamp means the timestamp is malformed or outside the tolerance.
	ErrBadTimestamp = errors.New("webhook: timestamp outside the tolerance")
	// ErrBadSignature means no signature matches the body.
	ErrBadSignature = errors.New("webhook: signature does not match")
	// ErrBadSecret means the secret is not a whsec_ secret.
	ErrBadSecret = errors.New("webhook: invalid signing secret")
	// ErrBadPayload means the signed body is not an event (or not the payload
	// asked for).
	ErrBadPayload = errors.New("webhook: the body is not an event")
)

// Verifier checks deliveries signed with one endpoint's secret, or with
// any of several during a secret rotation (NewMultiVerifier).
type Verifier struct {
	keys      [][]byte
	tolerance time.Duration
	now       func() time.Time
}

// Option configures a Verifier.
type Option func(*Verifier)

// WithTolerance sets the allowed clock distance (DefaultTolerance).
func WithTolerance(d time.Duration) Option { return func(v *Verifier) { v.tolerance = d } }

// WithClock sets the clock (tests).
func WithClock(now func() time.Time) Option { return func(v *Verifier) { v.now = now } }

// NewVerifier takes the endpoint's secret as Evide showed it (whsec_…).
func NewVerifier(secret string, opts ...Option) (*Verifier, error) {
	return NewMultiVerifier([]string{secret}, opts...)
}

// NewMultiVerifier accepts a delivery signed with any of the secrets: during
// a rotation (POST /webhook-endpoints/{id}/rotate-secret) Evide signs
// with the new and the previous secret for the overlap, so a receiver
// that holds both (or either) keeps verifying while it deploys the new
// one. Pass the new secret first; drop the old one after the overlap.
func NewMultiVerifier(secrets []string, opts ...Option) (*Verifier, error) {
	if len(secrets) == 0 {
		return nil, ErrBadSecret
	}
	v := &Verifier{tolerance: DefaultTolerance, now: time.Now}
	for _, secret := range secrets {
		key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
		if err != nil || len(key) == 0 {
			return nil, ErrBadSecret
		}
		v.keys = append(v.keys, key)
	}
	for _, o := range opts {
		o(v)
	}
	return v, nil
}

// Verify checks the delivery's signature and timestamp and decodes the
// event. Pass the raw body, exactly as received.
func (v *Verifier) Verify(h http.Header, body []byte) (*Event, error) {
	id, ts, sigs := h.Get(HeaderID), h.Get(HeaderTimestamp), h.Get(HeaderSignature)
	if id == "" || ts == "" || sigs == "" {
		return nil, ErrMissingHeaders
	}
	if strings.TrimLeft(ts, "0123456789") != "" {
		return nil, ErrBadTimestamp // digits only: no sign, no space
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return nil, ErrBadTimestamp
	}
	if d := v.now().Sub(time.Unix(sec, 0)); d > v.tolerance || d < -v.tolerance {
		return nil, ErrBadTimestamp
	}
	ok := false
	for _, key := range v.keys {
		want := sign(key, id, ts, body)
		for _, s := range strings.Fields(sigs) {
			version, sig, found := strings.Cut(s, ",")
			if found && version == "v1" && hmac.Equal([]byte(sig), []byte(want)) {
				ok = true
				break
			}
		}
		if ok {
			break
		}
	}
	if !ok {
		return nil, ErrBadSignature
	}
	var ev evide.Event
	if err := json.Unmarshal(body, &ev); err != nil {
		return nil, errors.Join(ErrBadPayload, err)
	}
	if ev.ID == "" || ev.Type == "" {
		return nil, ErrBadPayload
	}
	return &Event{Event: ev}, nil
}

// Sign returns the webhook-signature value for a delivery: what Evide
// sends (and what a test sending fake events needs), one v1 signature per
// secret, space-separated.
func (v *Verifier) Sign(id string, at time.Time, body []byte) string {
	parts := make([]string, len(v.keys))
	for i, key := range v.keys {
		parts[i] = "v1," + sign(key, id, strconv.FormatInt(at.Unix(), 10), body)
	}
	return strings.Join(parts, " ")
}

func sign(key []byte, id, ts string, body []byte) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + ts + "."))
	mac.Write(body)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// Event is a verified event.
type Event struct {
	evide.Event
}

// Decode unmarshals the event's data into the payload type of its Type
// (evide.DocumentEvent, PaymentEvent, CreditedEvent, InvoicedEvent).
func (e *Event) Decode(out any) error {
	if err := json.Unmarshal(e.Data, out); err != nil {
		return errors.Join(ErrBadPayload, fmt.Errorf("decode %s data: %w", e.Type, err))
	}
	return nil
}

// DecodeAs returns the event's data as T (evide.PaymentEvent for
// document.paid, …):
//
//	paid, err := webhook.DecodeAs[evide.PaymentEvent](ev)
func DecodeAs[T any](e *Event) (T, error) {
	var out T
	err := e.Decode(&out)
	return out, err
}
