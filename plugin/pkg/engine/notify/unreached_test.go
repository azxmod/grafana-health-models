package notify

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// unreachedNotifier: team 7 has a contact point, a bot channel and a Workflow link.
func unreachedNotifier(t *testing.T) *Notifier {
	n := enrichedNotifier(t)
	n.ops = func() Operations {
		return Operations{Notifications: true, Teams: []Team{{ID: "7", Targets: map[string]string{
			card.KindEnriched: "Mail", card.KindTeams: "19:channel", card.KindWorkflow: "https://example.invalid/wf"}}}}
	}
	return n
}

func failing(t *testing.T, n *Notifier, kind string, since time.Duration, reason, next string) {
	t.Helper()
	if err := n.messages.SetDelivery("7", kind, records.Delivery{At: time.Now().Add(-since), Error: reason, Next: next}); err != nil {
		t.Fatal(err)
	}
}

// A destination that keeps failing reaches the team as one alert per destination, after the wait, with the reason
// and the next step; it ends when the destination works again.
func TestUnreachedAfterTheWait(t *testing.T) {
	n := unreachedNotifier(t)
	failing(t, n, card.KindTeams, 30*time.Second, "The channel wasn't found: check the channel ID", "Paste the channel's link")
	if got := openCards(t, n); len(got) != 0 {
		t.Fatalf("within the wait: %v; want nothing yet", got)
	}
	failing(t, n, card.KindTeams, 5*time.Minute, "The bot can't sign in (see Configuration > Connections)", "Contact your Grafana admin: the Teams bot can't sign in.")
	got := openCards(t, n)
	if len(got) != 1 {
		t.Fatalf("after the wait: %v; want one", got)
	}
	l := got[0].Labels
	for k, want := range map[string]string{
		"problem": "unreached", "through": card.KindTeams, "team_id": "7", card.EnrichedLabel: "true",
		"reason":    "The bot can't sign in (see Configuration > Connections)",
		"next_step": "Contact your Grafana admin: the Teams bot can't sign in.",
		"summary":   "Your health model alerts don't reach Teams through the Teams bot",
	} {
		if l[k] != want {
			t.Errorf("%s = %q, want %q", k, l[k], want)
		}
	}
	// The Workflow link too: one alert each, and an error without words gets the general reason and next step
	failing(t, n, card.KindWorkflow, 5*time.Minute, "posting to Teams failed", "")
	got = openCards(t, n)
	if len(got) != 2 || got[1].Labels["through"] != card.KindWorkflow ||
		got[1].Labels["reason"] != "Teams refused the cards or didn't answer" || got[1].Labels["next_step"] == "" {
		t.Fatalf("both failing: %v", got)
	}
	// Working again: gone
	_ = n.messages.SetDelivery("7", card.KindTeams, records.Delivery{At: time.Now(), OK: true})
	_ = n.messages.SetDelivery("7", card.KindWorkflow, records.Delivery{At: time.Now(), OK: true})
	if got := openCards(t, n); len(got) != 0 {
		t.Errorf("working again: %v; want none", got)
	}
}

// Nothing for a destination the team no longer has, nor while Notifications are off.
func TestUnreachedOnlyForCurrentDestinations(t *testing.T) {
	n := unreachedNotifier(t)
	failing(t, n, card.KindTeams, time.Hour, "The channel wasn't found: check the channel ID", "Paste the channel's link")
	n.ops = enrichedOps // the contact point only
	if got := openCards(t, n); len(got) != 0 {
		t.Errorf("no bot channel any more: %v; want none", got)
	}
	n.ops = offOps
	if got := openCards(t, n); len(got) != 0 {
		t.Errorf("notifications off: %v; want none", got)
	}
}

// The wait is two checks and at least a minute.
func TestUnreachedWait(t *testing.T) {
	n := unreachedNotifier(t)
	if w := n.unreachedWait(); w != time.Minute {
		t.Errorf("default 30 s checks: %v, want 1m", w)
	}
	n.SetCheck(5 * time.Minute)
	if w := n.unreachedWait(); w != 10*time.Minute {
		t.Errorf("5 min checks: %v, want 10m", w)
	}
}

// An email that keeps failing reaches the team through its contact point, like the chat destinations.
func TestUnreachedEmail(t *testing.T) {
	n := enrichedNotifier(t)
	n.ops = func() Operations {
		return Operations{Notifications: true, Teams: []Team{{ID: "7", Targets: map[string]string{
			card.KindEnriched: "Mail", card.KindEmail: "a@x.com"}}}}
	}
	failing(t, n, card.KindEmail, 5*time.Minute, "the email wasn't sent: 550 no such user", "Check the addresses and the SMTP settings.")
	got := openCards(t, n)
	if len(got) != 1 {
		t.Fatalf("%v; want one alert", got)
	}
	l := got[0].Labels
	if l["through"] != card.KindEmail || l["summary"] != "Your health model alerts don't reach you by email" ||
		l["reason"] != "the email wasn't sent: 550 no such user" || l["next_step"] != "Check the addresses and the SMTP settings." {
		t.Errorf("%v", l)
	}
	failing(t, n, card.KindEmail, 5*time.Minute, "smtp down", "")
	if l := openCards(t, n)[0].Labels; l["reason"] != "the email wasn't sent" || l["next_step"] == "" {
		t.Errorf("an error without words: %v", l)
	}
}
