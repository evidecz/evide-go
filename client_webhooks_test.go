package evide

import (
	"context"
	"net/http"
	"sync"
	"testing"
)

// Events walks every page by nextCursor and stops when told.
func TestEventsIterator(t *testing.T) {
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/events" || r.URL.Query().Get("type") != "document.paid" {
			t.Errorf("request %s", r.URL)
		}
		switch r.URL.Query().Get("cursor") {
		case "":
			_, _ = w.Write([]byte(`{"events":[{"id":"evt_3"},{"id":"evt_2"}],"nextCursor":"2"}`))
		case "2":
			_, _ = w.Write([]byte(`{"events":[{"id":"evt_1"}]}`))
		default:
			t.Errorf("cursor %q", r.URL.Query().Get("cursor"))
		}
	})
	var ids []string
	for ev, err := range c.Events(context.Background(), EventsParams{Type: EventDocumentPaid}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, ev.ID)
	}
	if len(ids) != 3 || ids[0] != "evt_3" || ids[2] != "evt_1" {
		t.Fatalf("ids %v", ids)
	}
	n := 0
	for range c.Events(context.Background(), EventsParams{Type: EventDocumentPaid}) {
		n++
		break
	}
	if n != 1 {
		t.Fatal("break did not stop")
	}
}

// A webhook write retried after a 503 keeps its Idempotency-Key, so a
// rotation is never done twice; the caller's own key wins.
func TestWebhookWritesCarryOneIdempotencyKey(t *testing.T) {
	var mu sync.Mutex
	var keys []string
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		n := len(keys)
		mu.Unlock()
		if n == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"id":"1","secret":"whsec_x"}`))
	})
	out, err := c.RotateWebhookSecret(context.Background(), "1", -1)
	if err != nil || out.Secret == nil || *out.Secret != "whsec_x" {
		t.Fatalf("%+v %v", out, err)
	}
	if len(keys) != 2 || keys[0] == "" || keys[0] != keys[1] {
		t.Fatalf("keys %q", keys)
	}
	if _, err := c.TestWebhookEndpoint(context.Background(), "1", IdempotencyKey("mine")); err != nil {
		t.Fatal(err)
	}
	if keys[len(keys)-1] != "mine" {
		t.Fatalf("caller's key %q", keys[len(keys)-1])
	}
}
