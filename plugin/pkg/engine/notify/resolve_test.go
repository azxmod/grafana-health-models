package notify

import (
	"context"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// A new card is stored stale before its second step, the update that adds Resolve; one that failed, or a stop in
// between, is redone by the watcher from the stored record.
func TestResolveLinkIsRedoneAfterAFailedUpdate(t *testing.T) {
	f := &fakeBot{}
	n, file := testNotifier(t, f)
	n.signer = card.NewSigner("s")

	f.Gone = true // the update after the post fails
	sendAll(t, n, notifytest.On("checkout", "firing", "Unhealthy"))
	key := records.CardKeyOf(card.KindTeams, card.GroupKey(notifytest.On("checkout", "firing", "Unhealthy")))
	if c, ok := n.messages.Get(key); !ok || !c.Stale {
		t.Fatalf("the card is %+v, want stored and stale", c)
	}
	if got := n.messages.StaleCards(); len(got) != 1 {
		t.Fatalf("stale cards = %d, want 1", len(got))
	}

	// A new instance on the same file (after a stop) finds it stale; the round draws it with Resolve
	f.Gone = false
	again := &Notifier{channels: n.channels, messages: newRecords(file), ops: shopOps, signer: n.signer}
	again.redrawStale(context.Background())
	if len(f.Updates) != 1 || !strings.Contains(notifytest.LastUpdate(t, f), "/resolve?c=") {
		t.Fatalf("updates = %d, want one with the Resolve link", len(f.Updates))
	}
	if c, _ := again.messages.Get(key); c.Stale {
		t.Error("the card is still stale after it was drawn")
	}
	again.redrawStale(context.Background())
	if len(f.Updates) != 1 {
		t.Errorf("a card drawn is drawn again: %d updates", len(f.Updates))
	}
}
