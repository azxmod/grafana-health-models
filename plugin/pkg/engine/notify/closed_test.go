package notify

import (
	"context"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// closedCard is a notifier with a firing card closed with Resolve, and the closed card's link claims.
func closedCard(t *testing.T) (*Notifier, *fakeBot, card.Claims, card.Payload) {
	t.Helper()
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.signer = card.NewSigner("s")
	firing := notifytest.On("checkout", "firing", "Unhealthy")
	firing.ExternalURL = "http://grafana.example"
	sendAll(t, n, firing)
	key := records.CardKeyOf(card.KindTeams, card.GroupKey(firing))
	rec, ok := n.messages.Get(key)
	if !ok {
		t.Fatal("no card record")
	}
	c := card.Claims{Key: key, Ref: rec.Ref}
	if recorded, err := n.Close(context.Background(), c, "alice", false); err != nil || !recorded {
		t.Fatalf("Close = %v, %v", recorded, err)
	}
	if err := n.Draw(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	return n, f, c, firing
}

// firedAlerts drops the alert before Grafana sends its resolve: the resolve of a card closed with Resolve is not a card.
func TestGrafanasResolveOfAClosedCardPostsNothing(t *testing.T) {
	n, f, c, firing := closedCard(t)
	if !strings.Contains(notifytest.LastUpdate(t, f), "Checkout closed by alice") {
		t.Fatalf("the card is not drawn closed:\n%s", notifytest.LastUpdate(t, f))
	}
	posts, updates, replies := f.Posts, len(f.Updates), len(f.Replies)
	sendAll(t, n, notifytest.On("checkout", "resolved", "Unhealthy"))
	if f.Posts != posts || len(f.Updates) != updates || len(f.Replies) != replies {
		t.Errorf("the resolve posted %d, updated %d, replied %d; want nothing", f.Posts-posts, len(f.Updates)-updates, len(f.Replies)-replies)
	}
	if rec, _ := n.messages.Get(c.Key); rec.Closed == nil || !rec.Resolved {
		t.Errorf("the record = %+v, want it still closed", rec)
	}
	// A firing notification afterwards is a new incident: a new card
	sendAll(t, n, firing)
	if f.Posts != posts+1 {
		t.Errorf("posts = %d, want a new card for the new incident", f.Posts)
	}
}

func TestKnownURLIsTheLastCardsOrTheApps(t *testing.T) {
	n, _, c, _ := closedCard(t)
	if u := n.KnownURL(c); u != "http://grafana.example" {
		t.Errorf("KnownURL = %q, want the stored card's address", u)
	}
	if u := n.KnownURL(card.Claims{Key: "teams|team:9|x|y"}); u != "" {
		t.Errorf("KnownURL without a record or a service account = %q, want none", u)
	}
}

// A card Grafana resolved has no Resolve link; a firing one has.
func TestResolvedCardsHaveNoResolveLink(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.signer = card.NewSigner("s")
	sendAll(t, n, notifytest.On("checkout", "firing", "Unhealthy"))
	if !strings.Contains(notifytest.LastUpdate(t, f), "/resolve?c=") {
		t.Fatal("the firing card lacks Resolve")
	}
	sendAll(t, n, notifytest.On("checkout", "resolved", "Unhealthy"))
	if s := notifytest.LastUpdate(t, f); strings.Contains(s, "/resolve?c=") {
		t.Errorf("the resolved card has Resolve:\n%s", s)
	}
}
