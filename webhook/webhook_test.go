package webhook

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"

	evide "github.com/evidecz/evide-go"
)

var secret = "whsec_" + base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))

func delivery(t *testing.T, v *Verifier, at time.Time, body string) http.Header {
	t.Helper()
	h := http.Header{}
	h.Set(HeaderID, "msg_1")
	h.Set(HeaderTimestamp, strconv.FormatInt(at.Unix(), 10))
	h.Set(HeaderSignature, "v1,bm90IGl0 "+v.Sign("msg_1", at, []byte(body)))
	return h
}

func TestVerify(t *testing.T) {
	now := time.Unix(1_790_000_000, 0)
	v, err := NewVerifier(secret, WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	body := `{"id":"evt_1","type":"document.paid","version":1,"occurredAt":"2026-11-01T10:00:00Z","orgId":"1","brand":"bookitive","data":{"document":{"id":"9","number":"326110001"}}}`

	ev, err := v.Verify(delivery(t, v, now, body), []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	var data evide.PaymentEvent
	if err := ev.Decode(&data); err != nil {
		t.Fatal(err)
	}
	if ev.Type != evide.EventDocumentPaid || ev.Brand != "bookitive" || data.Document.Number != "326110001" {
		t.Errorf("event %+v data %+v", ev.Event, data)
	}

	cases := []struct {
		name string
		h    http.Header
		body string
		want error
	}{
		{"tampered body", delivery(t, v, now, body), body + " ", ErrBadSignature},
		{"stale", delivery(t, v, now.Add(-6*time.Minute), body), body, ErrBadTimestamp},
		{"future", delivery(t, v, now.Add(6*time.Minute), body), body, ErrBadTimestamp},
		{"no headers", http.Header{}, body, ErrMissingHeaders},
	}
	for _, c := range cases {
		if _, err := v.Verify(c.h, []byte(c.body)); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	other, _ := NewVerifier("whsec_" + base64.StdEncoding.EncodeToString([]byte("another secret")))
	other.now = v.now
	if _, err := other.Verify(delivery(t, v, now, body), []byte(body)); !errors.Is(err, ErrBadSignature) {
		t.Errorf("another endpoint's secret: %v", err)
	}
	if _, err := NewVerifier("whsec_!!"); !errors.Is(err, ErrBadSecret) {
		t.Errorf("bad secret: %v", err)
	}
}

// During a rotation Evide signs with the new and the previous secret: a
// receiver holding either (or both, NewMultiVerifier) verifies; after the
// overlap only the new signature comes, and the old secret alone fails.
func TestMultiVerifierRotation(t *testing.T) {
	now := time.Unix(1_790_000_000, 0)
	clock := WithClock(func() time.Time { return now })
	oldSecret := secret
	newSecret := "whsec_" + base64.StdEncoding.EncodeToString([]byte("fedcba9876543210fedcba9876543210"))
	body := `{"id":"evt_2","type":"document.issued","version":1,"occurredAt":"2026-11-01T10:00:00Z","orgId":"1","data":{}}`

	both, err := NewMultiVerifier([]string{newSecret, oldSecret}, clock)
	if err != nil {
		t.Fatal(err)
	}
	overlap := http.Header{}
	overlap.Set(HeaderID, "msg_2")
	overlap.Set(HeaderTimestamp, strconv.FormatInt(now.Unix(), 10))
	overlap.Set(HeaderSignature, both.Sign("msg_2", now, []byte(body)))

	onlyOld, _ := NewVerifier(oldSecret, clock)
	onlyNew, _ := NewVerifier(newSecret, clock)
	for name, v := range map[string]*Verifier{"both": both, "old": onlyOld, "new": onlyNew} {
		if _, err := v.Verify(overlap, []byte(body)); err != nil {
			t.Errorf("overlap, %s secret: %v", name, err)
		}
	}

	after := overlap.Clone()
	after.Set(HeaderSignature, onlyNew.Sign("msg_2", now, []byte(body)))
	if _, err := onlyOld.Verify(after, []byte(body)); !errors.Is(err, ErrBadSignature) {
		t.Errorf("after the overlap the old secret verified: %v", err)
	}
	if _, err := both.Verify(after, []byte(body)); err != nil {
		t.Errorf("after the overlap, both: %v", err)
	}
	if _, err := NewMultiVerifier(nil); !errors.Is(err, ErrBadSecret) {
		t.Errorf("no secrets: %v", err)
	}
	if _, err := NewMultiVerifier([]string{newSecret, "whsec_%%"}); !errors.Is(err, ErrBadSecret) {
		t.Errorf("a bad secret: %v", err)
	}
}

func TestBadPayloadAndTimestamps(t *testing.T) {
	v, err := NewVerifier("whsec_" + base64.StdEncoding.EncodeToString([]byte("0123456789abcdef")))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for body, want := range map[string]error{`not json`: ErrBadPayload, `{"id":"evt_1"}`: ErrBadPayload} {
		h := http.Header{}
		h.Set(HeaderID, "m")
		h.Set(HeaderTimestamp, strconv.FormatInt(now.Unix(), 10))
		h.Set(HeaderSignature, v.Sign("m", now, []byte(body)))
		if _, err := v.Verify(h, []byte(body)); !errors.Is(err, want) {
			t.Errorf("%s: %v", body, err)
		}
	}
	h := http.Header{}
	h.Set(HeaderID, "m")
	h.Set(HeaderTimestamp, "+"+strconv.FormatInt(now.Unix(), 10))
	h.Set(HeaderSignature, v.Sign("m", now, []byte(`{}`)))
	if _, err := v.Verify(h, []byte(`{}`)); !errors.Is(err, ErrBadTimestamp) {
		t.Errorf("a + timestamp: %v", err)
	}
	ev := &Event{}
	ev.Data = []byte(`{"document":{"id":"9"}}`)
	got, err := DecodeAs[evide.PaymentEvent](ev)
	if err != nil || got.Document.ID != "9" {
		t.Errorf("DecodeAs %+v %v", got, err)
	}
}

// WithTolerance widens or narrows the accepted clock skew; a payload that
// does not fit the target type is an error, not a zero value.
func TestToleranceAndDecode(t *testing.T) {
	now := time.Unix(1_790_000_000, 0)
	body := `{"id":"evt_2","type":"eet.sale.confirmed","version":1,"occurredAt":"2026-11-01T10:00:00Z","orgId":"1","data":"not an object"}`
	strict, err := NewVerifier(secret, WithClock(func() time.Time { return now }), WithTolerance(10*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := strict.Verify(delivery(t, strict, now.Add(-time.Minute), body), []byte(body)); err == nil {
		t.Error("a minute old: want an error with a 10 s tolerance")
	}
	loose, _ := NewVerifier(secret, WithClock(func() time.Time { return now }), WithTolerance(time.Hour))
	ev, err := loose.Verify(delivery(t, loose, now.Add(-30*time.Minute), body), []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	var data evide.EETSaleEvent
	if err := ev.Decode(&data); err == nil {
		t.Error("a string as an object: want an error")
	}
	if _, err := DecodeAs[evide.EETSaleEvent](ev); err == nil {
		t.Error("DecodeAs: want an error")
	}
}

// A wrong secret, a missing header and a signature of another body are
// all refused.
func TestRefusals(t *testing.T) {
	now := time.Unix(1_790_000_000, 0)
	body := `{"id":"evt_3","type":"webhook.ping","version":1,"occurredAt":"2026-11-01T10:00:00Z","orgId":"1","data":{}}`
	v, _ := NewVerifier(secret, WithClock(func() time.Time { return now }))
	other, _ := NewVerifier("whsec_"+base64.StdEncoding.EncodeToString([]byte("ffffffffffffffffffffffffffffffff")), WithClock(func() time.Time { return now }))
	if _, err := v.Verify(delivery(t, other, now, body), []byte(body)); err == nil {
		t.Error("another endpoint's secret: want an error")
	}
	h := delivery(t, v, now, body)
	h.Del(HeaderSignature)
	if _, err := v.Verify(h, []byte(body)); err == nil {
		t.Error("no signature: want an error")
	}
	if _, err := v.Verify(delivery(t, v, now, body), []byte(body+" ")); err == nil {
		t.Error("a changed body: want an error")
	}
	if _, err := NewVerifier("not-a-secret"); err == nil {
		t.Error("a secret without whsec_: want an error")
	}
}
