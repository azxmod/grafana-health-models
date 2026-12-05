package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
)

func notifyOf(t *testing.T, n *Notifier, p card.Payload) {
	t.Helper()
	b, _ := json.Marshal(p)
	w := httptest.NewRecorder()
	n.HandleNotify(w, httptest.NewRequest(http.MethodPost, "/notify", bytes.NewReader(b)))
	if w.Code >= 300 {
		t.Fatalf("notify answered %d: %s", w.Code, w.Body)
	}
}

// Every firing incident is numbered when the webhook sees it, whether or not anything is posted: notifications off, no
// team to tell. Asked again it has the same number, and a card posted later keeps it.
func TestIncidentIsNumberedWhenNothingIsPosted(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	since := time.Date(2026, 10, 22, 9, 12, 0, 0, time.UTC)
	if mem.Numbers() != 0 {
		t.Fatalf("numbers before: %d", mem.Numbers())
	}

	n.ops = offOps
	notifyOf(t, n, notifytest.On("checkout", "firing", "Degraded"))
	if mem.Numbers() != 1 {
		t.Fatalf("notifications off: %d numbers, want 1", mem.Numbers())
	}
	checkout, err := mem.IncidentNumber(context.Background(), notifytest.ShopID, "checkout", since)
	if err != nil || checkout != 1 {
		t.Fatalf("checkout's number %d, %v", checkout, err)
	}

	n.ops = teamsOps() // on, no team: no owner
	notifyOf(t, n, notifytest.On("search", "firing", "Degraded"))
	notifyOf(t, n, notifytest.On("search", "firing", "Degraded")) // sent again
	if mem.Numbers() != 2 {
		t.Fatalf("no owner: %d numbers, want 2 (checkout, search)", mem.Numbers())
	}
	// A resolved notification is no new incident
	notifyOf(t, n, notifytest.On("cache", "resolved", "Healthy"))
	if mem.Numbers() != 2 {
		t.Errorf("a resolve numbered something: %d", mem.Numbers())
	}

	// The card posted later for the numbered incident keeps its number
	n.ops = shopOps
	sendAll(t, n, notifytest.On("checkout", "firing", "Degraded"))
	for _, c := range n.messages.Open() {
		if c.Timeline == nil || c.Timeline.Number != checkout {
			t.Errorf("card number %+v, want %d", c.Timeline, checkout)
		}
	}
	if mem.Numbers() != 2 {
		t.Errorf("the post burned a number: %d", mem.Numbers())
	}
}
