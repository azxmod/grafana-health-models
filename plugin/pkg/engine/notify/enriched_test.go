package notify

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
)

// The enriched alerts are dropped if a notification policy routes them to the app's contact point: no card, no loop.
func TestEnrichedAlertsAreNotCards(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	a := alert("firing", "Unhealthy")
	a.Labels[card.EnrichedLabel] = "true"
	body, _ := json.Marshal(card.Payload{Alerts: []card.Alert{a}})
	w := httptest.NewRecorder()
	n.HandleNotify(w, httptest.NewRequest(http.MethodPost, "/notify", strings.NewReader(string(body))))
	if w.Code != http.StatusNoContent || len(f.Calls) != 0 {
		t.Errorf("%d, calls %v; want nothing posted", w.Code, f.Calls)
	}
	// A group with both: the card is about the real alert
	body, _ = json.Marshal(card.Payload{Alerts: []card.Alert{a, alert("firing", "Degraded")}})
	w = httptest.NewRecorder()
	n.HandleNotify(w, httptest.NewRequest(http.MethodPost, "/notify", strings.NewReader(string(body))))
	if len(f.Calls) != 1 {
		t.Errorf("calls %v; want one card", f.Calls)
	}
}

// enrichedOps: team 7 has a contact point and nothing else, so its cards are enriched alerts only.
func enrichedOps() Operations {
	return Operations{Notifications: true, Teams: []Team{{ID: "7", Targets: map[string]string{card.KindEnriched: "Mail"}}}}
}

func openCards(t *testing.T, n *Notifier) []OpenCard {
	t.Helper()
	return openCardsOf(t, n, "7")
}

func openCardsOf(t *testing.T, n *Notifier, team string) []OpenCard {
	t.Helper()
	w := httptest.NewRecorder()
	n.HandleOpenCards(w, httptest.NewRequest(http.MethodGet, "/open-cards?team="+team, nil))
	if w.Code == http.StatusForbidden {
		return nil
	}
	var cards []OpenCard
	if err := json.Unmarshal(w.Body.Bytes(), &cards); err != nil || w.Code != http.StatusOK {
		t.Fatalf("%d %s: %v", w.Code, w.Body, err)
	}
	return cards
}

func enrichedNotifier(t *testing.T) *Notifier {
	n, _ := testNotifier(t, &fakeBot{})
	delete(n.channels, card.KindTeams)
	n.channels[card.KindEnriched] = enrichedChannel{}
	n.ops = enrichedOps
	n.pics.Images = fakeUploads{}
	return n
}

// The open cards are the enriched alerts: firing cards with their labels and text, gone when resolved or muted.
func TestOpenCardsFollowTheCards(t *testing.T) {
	n := enrichedNotifier(t)
	img := card.GraphImage{Dark: "https://img/c/dark.png", Light: "https://img/c/light.png", Stable: "https://img/c/stable.png"}
	p := card.Payload{ExternalURL: "http://grafana/", Alerts: []card.Alert{alert("firing", "Degraded")}}
	if got := openCards(t, n); len(got) != 0 {
		t.Fatalf("before any card: %v", got)
	}
	if err := n.send(context.Background(), p, img, nil); err != nil {
		t.Fatal(err)
	}
	got := openCards(t, n)
	if len(got) != 1 {
		t.Fatalf("cards = %v, want one", got)
	}
	l := got[0].Labels
	if l["azxmod_enriched"] != "true" || l["commitment"] != "Checkout" || l["model"] != "shop" || l["state"] != "Degraded" ||
		l["severity"] != "Sev1" || l["source"] != "azure" || l["owner"] != "" || l["image_url"] != "https://img/c/stable.png" ||
		l["summary"] != "Checkout is degraded" || !strings.Contains(l["entity_url"], "var-entity=checkout") ||
		!strings.HasPrefix(l["model_url"], "http://grafana/d/azxmod-healthmodels-model/") || strings.Contains(l["model"], "/subscriptions") {
		t.Errorf("card = %v", l)
	}
	if len(l) != 12 || l["team_id"] != "7" {
		t.Errorf("labels = %v; want the stable set and the team only (no description, start time or Azure links)", l)
	}
	// Worse: the same card, updated
	if err := n.send(context.Background(), card.Payload{ExternalURL: "http://grafana/", Alerts: []card.Alert{alert("firing", "Unhealthy")}}, img, nil); err != nil {
		t.Fatal(err)
	}
	if got = openCards(t, n); len(got) != 1 || got[0].Labels["state"] != "Unhealthy" {
		t.Errorf("after the change: %v", got)
	}
	// Muted: left out, the card still open
	group := card.TeamGroup("7", card.GroupKey(p))
	if err := n.messages.SetMute(group, records.Mute{Muted: card.Muted{Until: time.Now().Add(time.Hour), By: "editor"}}); err != nil {
		t.Fatal(err)
	}
	if got = openCards(t, n); len(got) != 0 {
		t.Errorf("muted: %v, want none", got)
	}
	if err := n.messages.SetMute(group, records.Mute{Muted: card.Muted{Until: time.Now().Add(-time.Hour), By: "editor"}}); err != nil {
		t.Fatal(err)
	}
	if got = openCards(t, n); len(got) != 1 {
		t.Errorf("mute ended: %v, want the card back", got)
	}
	// Resolved: gone
	if err := n.send(context.Background(), card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}}, img, nil); err != nil {
		t.Fatal(err)
	}
	if got = openCards(t, n); len(got) != 0 {
		t.Errorf("resolved: %v, want none", got)
	}
}

func TestOpenCardsNothingWhenOff(t *testing.T) {
	// No team with a contact point: no card is kept for it
	n, _ := testNotifier(t, &fakeBot{})
	_ = n.send(context.Background(), card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}, card.GraphImage{}, nil)
	if got := openCards(t, n); len(got) != 0 {
		t.Errorf("setting off: %v", got)
	}
	// Notifications off: none, though the cards are open
	n = enrichedNotifier(t)
	_ = n.send(context.Background(), card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}, card.GraphImage{}, nil)
	n.ops = offOps
	if got := openCards(t, n); len(got) != 0 {
		t.Errorf("notifications off: %v", got)
	}
	// No team asked: none; another team's: none
	n = enrichedNotifier(t)
	_ = n.send(context.Background(), card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}, card.GraphImage{}, nil)
	for _, team := range []string{"", "8"} {
		if got := openCardsOf(t, n, team); len(got) != 0 {
			t.Errorf("team %q: %v; want none", team, got)
		}
	}
}

// A team with only a contact point receives: its card is kept in its own group, a Following copy of another team in the
// copy's group, and each team's open cards are its own, the copy marked and naming who acts.
func TestOpenCardsAreTheTeamsOwnAndItsCopies(t *testing.T) {
	n, _ := testNotifier(t, &fakeBot{})
	delete(n.channels, card.KindTeams)
	n.channels[card.KindEnriched] = enrichedChannel{}
	m := ownership.Model{Owner: "7", Subscriptions: map[string]ownership.Subscription{
		"8": {Kind: ownership.KindFollowing, All: true}}}
	teams := []Team{{ID: "7", Targets: map[string]string{card.KindEnriched: "Mail"}},
		{ID: "8", Targets: map[string]string{card.KindEnriched: "Hook"}}}
	n.ops = func() Operations {
		o := opsOf(m, teams...)
		d := ownership.Destinations{"7": teams[0].Targets, "8": teams[1].Targets}
		o.Copies = func(model, entity string) []ownership.Copy { return ownership.Copies(m, d, entity) }
		o.Owner = func(string) string { return "Application team" }
		return o
	}
	p := card.Payload{ExternalURL: "http://grafana/", Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	if err := n.send(context.Background(), p, card.GraphImage{}, nil); err != nil {
		t.Fatal(err)
	}
	own, copied := openCardsOf(t, n, "7"), openCardsOf(t, n, "8")
	if len(own) != 1 || own[0].Labels["team_id"] != "7" || own[0].Labels["copy"] != "" {
		t.Errorf("owner's cards = %v; want its own card, not a copy", own)
	}
	if len(copied) != 1 || copied[0].Labels["team_id"] != "8" || copied[0].Labels["copy"] != "true" ||
		copied[0].Labels["owner"] != "Application team" {
		t.Errorf("follower's cards = %v; want the copy, marked and naming the owner", copied)
	}
}

// The resource is for Editors, Admins and the datasource's service account.
// A card drawn again (a state-preserving update, the watcher's redraw) keeps the labels of its alert: the images'
// links change every time, the enriched alert's image is a copy under one name with one expiry.
func TestEnrichedLabelsStayTheSameWhenTheCardIsDrawnAgain(t *testing.T) {
	n, _ := renderingNotifier(t, png)
	n.channels[card.KindEnriched] = enrichedChannel{}
	n.ops = enrichedOps
	ctx := context.Background()
	p := card.Payload{ExternalURL: "http://grafana/", Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	draw := func() card.GraphImage { return n.pics.Image(ctx, "shop", "/m", "checkout", "", n.stableImage(p)) }

	first := draw()
	time.Sleep(5 * time.Millisecond) // the other images' names carry the time
	second := draw()
	if first.Stable == "" || first.Stable != second.Stable || first.Light == second.Light {
		t.Fatalf("images %+v then %+v; want the same stable link and new ones for the card", first, second)
	}
	if !strings.Contains(first.Stable, "enriched/") || !strings.Contains(first.Stable, "Unhealthy") || !strings.Contains(first.Stable, "20261022T091200Z") {
		t.Errorf("stable link %s; want the group, the state and the start in its name", first.Stable)
	}
	if err := n.send(ctx, p, first, nil); err != nil {
		t.Fatal(err)
	}
	before := openCards(t, n)
	// The watcher's redraw, and a notification of the same state
	if err := n.send(ctx, p, second, nil); err != nil {
		t.Fatal(err)
	}
	if after := openCards(t, n); len(before) != 1 || len(after) != 1 || !maps.Equal(before[0].Labels, after[0].Labels) {
		t.Errorf("labels changed on a redraw:\n%v\n%v", before, after)
	}
	// Another state or another start is another alert, and only then
	worse := card.Payload{ExternalURL: "http://grafana/", Alerts: []card.Alert{alert("firing", "Degraded")}}
	if got := n.stableImage(worse).Name; got == n.stableImage(p).Name {
		t.Errorf("the same name %s for another state", got)
	}
}
