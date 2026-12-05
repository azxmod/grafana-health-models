package devseed

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// recorder is the timeline's recorder over the database (the timeline package is a feature, so not imported here).
type recorder struct {
	alertevents.Recorder
	d *db.DB
}

func (r recorder) Record(ctx context.Context, e alertevents.Event) error {
	b, _ := json.Marshal(e.Detail)
	change := db.NoChange
	switch e.Kind {
	case alertevents.Recovered, alertevents.Resolved, alertevents.Closed:
		change = db.EndsIncident
	case alertevents.Fired, alertevents.Back, alertevents.Flapping, alertevents.State:
		change = db.ReopensIncident
	}
	return r.d.AddAlertEvent(ctx, db.AlertEvent{Model: e.Model, Entity: e.Entity, Fired: e.Fired, Key: e.NaturalKey(), At: e.At,
		Kind: string(e.Kind), Actor: e.Actor, Card: e.Card, Team: e.Team, Detail: string(b), Incident: change})
}

func (r recorder) IncidentNumber(ctx context.Context, model, entity string, fired time.Time) (int64, error) {
	return r.d.IncidentNumber(ctx, model, entity, fired)
}

var now = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

func newSeeder(t *testing.T) (*Seeder, *db.DB) {
	d := dbtest.DB(t)
	rec := records.New(state.OpenUnlocked(state.Use(statetest.At(t.TempDir()))))
	return &Seeder{H: func() (*db.DB, error) { return d, nil }, Events: recorder{d: d}, Records: rec}, d
}

func plan(tag string) Plan {
	fired := now.Add(-48 * time.Hour)
	return Plan{Tag: tag,
		Alerts: []Alert{{Model: "custom/shop", Entity: "checkout", Fired: fired, Commitment: "Checkout", ModelName: "Shop", Events: []Event{
			{At: fired, Kind: "fired", Card: "1", Detail: map[string]any{"state": "Degraded"}},
			{At: fired.Add(20 * time.Minute), Kind: "recovered"}}}},
		Transitions: []Transition{{Model: "shop", Entity: "checkout", At: fired, New: "Degraded", Previous: "Healthy"},
			{Model: "shop", Entity: "checkout", At: fired.Add(20 * time.Minute), New: "Healthy", Previous: "Degraded"}},
		Signals: []Signal{{Model: "shop", Entity: "checkout", Signal: "errors", At: fired, State: "Degraded"}},
		Windows: []maintenance.Window{{Name: "Patching", Start: fired, End: fired.Add(time.Hour), Targets: []maintenance.Target{{ModelID: "custom/shop"}}}},
		Cards:   []Card{{Ref: "1", Fired: fired, Closed: fired.Add(time.Hour), Why: "paused", Labels: map[string]string{"model_id": "custom/shop", "entity": "checkout"}}},
	}
}

func counts(t *testing.T, s *Seeder, d *db.DB) (int, int, int, int, int) {
	t.Helper()
	ctx := context.Background()
	from, to := now.Add(-72*time.Hour), now
	ev, err := d.AlertEventsFiredIn(ctx, "custom/shop", from, to)
	if err != nil {
		t.Fatal(err)
	}
	ts, _ := d.Transitions(ctx, "shop", "checkout", from, to)
	gs, _ := d.SignalPoints(ctx, "shop", "checkout", "errors", from, to)
	cards := 0
	if _, ok := s.Records.Get(cardKey("a", "", "custom/shop", "checkout", "1")); ok {
		cards = 1
	}
	return len(ev), len(ts), len(gs), len(s.Records.AllWindows()), cards
}

func TestApplyWritesAndAgainLeavesOneRun(t *testing.T) {
	s, d := newSeeder(t)
	ctx := context.Background()
	for range 2 {
		res, err := s.Apply(ctx, plan("a"))
		if err != nil {
			t.Fatal(err)
		}
		if res.Alerts != 1 || res.Events != 2 || res.Transitions != 2 || res.Signals != 1 || res.Windows != 1 || res.Cards != 1 {
			t.Fatalf("result %+v", res)
		}
		if ev, ts, gs, ws, cs := counts(t, s, d); ev != 2 || ts != 2 || gs != 1 || ws != 1 || cs != 1 {
			t.Fatalf("after a run: %d events, %d transitions, %d signals, %d windows, %d cards", ev, ts, gs, ws, cs)
		}
	}
	// The incident is numbered and ended by its events
	in, ok, err := d.IncidentByNumber(ctx, 2)
	if err != nil || !ok || in.Ended.IsZero() {
		t.Fatalf("second run's incident: %+v %v %v (numbers are made again, the end follows the events)", in, ok, err)
	}
}

func TestClearTakesBackOneTagOrAll(t *testing.T) {
	s, d := newSeeder(t)
	ctx := context.Background()
	other := plan("b")
	other.Alerts[0].Entity = "search"
	other.Alerts[0].Fired = other.Alerts[0].Fired.Add(-24 * time.Hour)
	other.Windows = nil
	other.Cards = nil
	for _, p := range []Plan{plan("a"), other} {
		if _, err := s.Apply(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	res, err := s.Clear(ctx, "a")
	if err != nil || res.Alerts != 1 || res.Windows != 1 || res.Cards != 1 {
		t.Fatalf("clear a: %+v %v", res, err)
	}
	if ev, _, _, ws, cs := counts(t, s, d); ev != 2 || ws != 0 || cs != 0 {
		t.Fatalf("b's alert stays: %d events, %d windows, %d cards", ev, ws, cs)
	}
	res, err = s.Clear(ctx, "")
	if err != nil || res.Alerts != 1 || len(res.Tags) != 1 || res.Tags[0] != "b" {
		t.Fatalf("clear all: %+v %v", res, err)
	}
	if ev, ts, gs, ws, cs := counts(t, s, d); ev+ts+gs+ws+cs != 0 {
		t.Fatalf("left behind: %d %d %d %d %d", ev, ts, gs, ws, cs)
	}
	if res, err = s.Clear(ctx, ""); err != nil || len(res.Tags) != 0 {
		t.Fatalf("nothing to clear: %+v %v", res, err)
	}
}

func TestClearLeavesOtherRowsAlone(t *testing.T) {
	s, d := newSeeder(t)
	ctx := context.Background()
	live := db.Transition{Model: "shop", Entity: "checkout", At: now.Add(-time.Hour), New: "Healthy"}
	if err := d.RecordTransitions(ctx, []db.Transition{live}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(ctx, plan("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Clear(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if ts, _ := d.Transitions(ctx, "shop", "checkout", now.Add(-72*time.Hour), now); len(ts) != 1 {
		t.Fatalf("a row the seed didn't write was removed: %v", ts)
	}
}

func call(a *API, method, target, body, role string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r = r.WithContext(backend.WithUser(r.Context(), &backend.User{Login: "u", Role: role}))
	w := httptest.NewRecorder()
	a.HandleFast(w, r)
	return w
}

func TestHandlerIsForAdminsAndChecksTheTag(t *testing.T) {
	s, _ := newSeeder(t)
	a := &API{Seeder: s}
	body, _ := json.Marshal(plan("a"))
	for _, role := range []string{"Viewer", "Editor"} {
		for _, m := range []string{http.MethodPost, http.MethodDelete} {
			if w := call(a, m, "/seed/fast", string(body), role); w.Code != http.StatusForbidden {
				t.Errorf("%s %s: %d", role, m, w.Code)
			}
		}
	}
	if w := call(a, http.MethodPost, "/seed/fast", string(body), "Admin"); w.Code != http.StatusOK {
		t.Errorf("admin POST: %d %s", w.Code, w.Body)
	}
	if w := call(a, http.MethodDelete, "/seed/fast", "", "Admin"); w.Code != http.StatusOK {
		t.Errorf("admin DELETE: %d %s", w.Code, w.Body)
	}
	if w := call(a, http.MethodPost, "/seed/fast", `{"tag":"../x"}`, "Admin"); w.Code != http.StatusBadRequest {
		t.Errorf("a bad tag: %d", w.Code)
	}
	if w := call(a, http.MethodGet, "/seed/fast", "", "Admin"); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d", w.Code)
	}
}

func TestALiveCardSurvivesApplyAndClear(t *testing.T) {
	s, _ := newSeeder(t)
	ctx := context.Background()
	// the live card of the same team, model and entity, and one under the key a seeded card of another run would have
	live := "teams|team:7|custom/shop|checkout"
	if err := s.Records.Put(live, records.Card{Resolved: false, At: now}); err != nil {
		t.Fatal(err)
	}
	p := plan("a")
	p.Cards[0].Team = "7"
	for i := range p.Alerts[0].Events {
		p.Alerts[0].Events[i].Team = "7"
	}
	if _, err := s.Apply(ctx, p); err != nil {
		t.Fatal(err)
	}
	if c, ok := s.Records.Get(live); !ok || c.At != now {
		t.Fatal("Apply replaced the live card")
	}
	seeded := cardKey("a", "7", "custom/shop", "checkout", "1")
	if seeded == live {
		t.Fatal("the seeded key is the live one")
	}
	if _, ok := s.Records.Get(seeded); !ok {
		t.Fatal("the seeded card isn't there")
	}
	if _, err := s.Clear(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Records.Get(live); !ok {
		t.Error("Clear removed the live card")
	}
	if _, ok := s.Records.Get(seeded); ok {
		t.Error("Clear left the seeded card")
	}
}

func TestACardKeyInTheRecordsIsRefused(t *testing.T) {
	s, _ := newSeeder(t)
	if err := s.Records.Put(cardKey("a", "", "custom/shop", "checkout", "1"), records.Card{At: now}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(context.Background(), plan("a")); err == nil {
		t.Fatal("a card was replaced")
	}
}

func TestARealIncidentIsLeftAloneAndSkipped(t *testing.T) {
	s, d := newSeeder(t)
	ctx := context.Background()
	p := plan("a")
	fired := p.Alerts[0].Fired
	// a real incident that opened a minute before the seeded one: the seeded would join it
	real := fired.Add(-time.Minute)
	if _, err := d.IncidentNumber(ctx, "custom/shop", "checkout", real); err != nil {
		t.Fatal(err)
	}
	if err := d.AddAlertEvent(ctx, db.AlertEvent{Model: "custom/shop", Entity: "checkout", Fired: real, Key: "k", At: real, Kind: "fired", Detail: "{}"}); err != nil {
		t.Fatal(err)
	}
	res, err := s.Apply(ctx, p)
	if err != nil || res.Alerts != 0 || len(res.Skipped) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := s.Clear(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if ev, _ := d.AlertEvents(ctx, "custom/shop", "checkout", real); len(ev) != 1 {
		t.Fatalf("the real incident's events: %d", len(ev))
	}
	if n, _ := d.IncidentNumberOf(ctx, "custom/shop", "checkout", real); n == 0 {
		t.Fatal("the real incident lost its number")
	}
}

func TestClearDeletesOnlyEventsWithTheMarker(t *testing.T) {
	s, d := newSeeder(t)
	ctx := context.Background()
	p := plan("a")
	if _, err := s.Apply(ctx, p); err != nil {
		t.Fatal(err)
	}
	// a real event of the same incident arrives later
	at := p.Alerts[0].Fired.Add(5 * time.Minute)
	if err := d.AddAlertEvent(ctx, db.AlertEvent{Model: "custom/shop", Entity: "checkout", Fired: p.Alerts[0].Fired, Key: "real", At: at, Kind: "updated", Detail: `{"text":"x"}`}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Clear(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	ev, _ := d.AlertEvents(ctx, "custom/shop", "checkout", p.Alerts[0].Fired)
	if len(ev) != 1 || ev[0].Kind != "updated" {
		t.Fatalf("left: %+v", ev)
	}
	if n, _ := d.IncidentNumberOf(ctx, "custom/shop", "checkout", p.Alerts[0].Fired); n == 0 {
		t.Error("the incident went while a real event still names it")
	}
}

func TestHistoryWhereRealRowsAreIsSkippedWhole(t *testing.T) {
	s, d := newSeeder(t)
	ctx := context.Background()
	p := plan("a")
	mid := p.Transitions[0].At.Add(10 * time.Minute)
	if err := d.RecordTransitions(ctx, []db.Transition{{Model: "shop", Entity: "checkout", At: mid, New: "Unhealthy"}}); err != nil {
		t.Fatal(err)
	}
	res, err := s.Apply(ctx, p)
	if err != nil || res.Transitions != 0 || len(res.Skipped) != 1 || res.Signals != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := s.Clear(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	ts, _ := d.Transitions(ctx, "shop", "checkout", now.Add(-72*time.Hour), now)
	if len(ts) != 1 || !ts[0].At.Equal(mid) {
		t.Fatalf("the real row: %+v", ts)
	}
}

func TestARealSignalPointIsNeitherReplacedNorTakenBack(t *testing.T) {
	s, d := newSeeder(t)
	ctx := context.Background()
	p := plan("a")
	// a real row at exactly the instant of a seeded one, outside the span's other rows' window check (a signal point)
	v := 1.0
	if err := d.RecordSignalPoints(ctx, []db.SignalPoint{{Model: "shop", Entity: "checkout", Signal: "errors", At: p.Signals[0].At, State: "Healthy", Value: &v}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(ctx, p); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Clear(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	gs, _ := d.SignalPoints(ctx, "shop", "checkout", "errors", now.Add(-72*time.Hour), now)
	if len(gs) != 1 || gs[0].State != "Healthy" {
		t.Fatalf("the real point: %+v", gs)
	}
}
