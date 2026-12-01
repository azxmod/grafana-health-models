package diagnostics

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

func openCardOf(team, entity, state string, fired time.Time) (string, records.Card) {
	group := card.TeamGroup(team, modelOwned+"|"+entity)
	p := &card.Payload{Alerts: []card.Alert{{Status: "firing", Labels: map[string]string{
		"model_id": modelOwned, "model": "Owned", "entity": entity, "commitment": entity, "state": state,
		"severity": "Sev1", "fired": fired.Format(time.RFC3339)}}}}
	return records.CardKeyOf(card.KindTeams, group), records.Card{Payload: p, At: fired.Add(time.Minute)}
}

func TestOpenCardsListsOneRowPerCardWithItsMode(t *testing.T) {
	f := newDiagFixture(t)
	// The owner has a channel: its card of an entity nobody is assigned is the owner's
	if _, err := f.a.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Teams["7"] = operations.Team{Channel: "owner-channel"}
		return cur, nil
	}); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	cards := map[string]records.Card{}
	for _, c := range []struct{ team, entity, state string }{
		{"9", "web", "Degraded"},                    // an Assigned team covers web
		{"7", "api", "Unhealthy"},                   // no one is assigned api: the owner gets it
		{card.FollowTeam("10"), "api", "Unhealthy"}, // a Following copy
	} {
		k, c := openCardOf(c.team, c.entity, c.state, at)
		cards[k] = c
	}
	// A "can't read" card is a row of its own, in place of entity and model: the title and the cause
	for _, team := range []string{"7", "9"} {
		cards["teams|"+card.TeamGroup(team, "DatasourceError")] = records.Card{At: at, Timeline: &card.Timeline{Since: at.Add(-time.Hour)},
			Payload: &card.Payload{Alerts: []card.Alert{{Status: "firing", Labels: map[string]string{"alertname": "DatasourceError"},
				Annotations: map[string]string{"Error": "AADSTS7000215: invalid client secret"}}}}}
	}
	f.a.OpenCards = func() map[string]records.Card { return cards }
	f.a.TeamName = func(_ context.Context, id string) string { return "Team " + id }

	w := httptest.NewRecorder()
	f.a.HandleOpenCards(w, httptest.NewRequest(http.MethodGet, "/cards", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	var got []openCard
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 {
		t.Fatalf("got %d rows, want 5: %s", len(got), w.Body)
	}
	// The "can't read" cards, open the longest, have their title and cause and no model; the card goes to the teams that
	// own a model (Owner), a team that doesn't own one has no mode
	for i, mode := range []string{card.ModeOwner, ""} {
		r := got[i]
		if !r.ReadError || r.Entity != "Can't read Azure" || r.Cause != "Grafana can't sign in to Azure" || r.ModelID != "" ||
			r.Team != []string{"7", "9"}[i] || r.Mode != mode || !r.Since.Equal(at.Add(-time.Hour)) || r.Card == "" {
			t.Errorf("read error row %d = %+v, want mode %q", i, r, mode)
		}
	}
	got = got[2:]
	// Unhealthy first
	want := [][3]string{{"api", "10", card.ModeFollowing}, {"api", "7", card.ModeOwner}, {"web", "9", card.ModeAssigned}}
	for i, r := range got {
		if r.Entity != want[i][0] || r.Team != want[i][1] || r.Mode != want[i][2] {
			t.Errorf("row %d = %s/%s/%s, want %v", i, r.Entity, r.Team, r.Mode, want[i])
		}
		if r.Channel != "Teams" || r.TeamName != "Team "+r.Team || !r.Since.Equal(at) || r.Card == "" {
			t.Errorf("row %d = %+v", i, r)
		}
	}
}

func TestOpenCardsNoneIsAnEmptyList(t *testing.T) {
	f := newDiagFixture(t)
	w := httptest.NewRecorder()
	f.a.HandleOpenCards(w, httptest.NewRequest(http.MethodGet, "/cards", nil))
	var got []openCard
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got == nil || len(got) != 0 {
		t.Errorf("body %q, err %v", w.Body, err)
	}
}

// A card of tools/card (group test| or demo|) is flagged, so a tool that waits for a real alert's card can skip it.
func TestOpenCardsFlagsTestAndDemoCards(t *testing.T) {
	f := newDiagFixture(t)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	cards := map[string]records.Card{}
	for _, prefix := range []string{"", "test|", "demo|run1|"} {
		group := card.TeamGroup("9", prefix+modelOwned+"|web")
		p := &card.Payload{Alerts: []card.Alert{{Status: "firing", Labels: map[string]string{
			"model_id": modelOwned, "entity": "web", "fired": at.Format(time.RFC3339)}}}}
		cards[records.CardKeyOf(card.KindTeams, group)] = records.Card{Payload: p, At: at}
	}
	f.a.OpenCards = func() map[string]records.Card { return cards }
	f.a.TeamName = func(_ context.Context, id string) string { return "Team " + id }
	w := httptest.NewRecorder()
	f.a.HandleOpenCards(w, httptest.NewRequest(http.MethodGet, "/cards", nil))
	var got []openCard
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	tests := 0
	for _, r := range got {
		if r.Test {
			tests++
		}
	}
	if len(got) != 3 || tests != 2 {
		t.Errorf("%d rows, %d flagged test; want 3 and 2", len(got), tests)
	}
}
