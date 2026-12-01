package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestBuildPlanSharesDuration(t *testing.T) {
	plan := buildPlan(scenarios, 2*time.Hour)
	var total time.Duration
	for _, s := range plan {
		total += s.Pause
		if s.Kind == kPause && s.Pause < s.Min {
			t.Errorf("pause %v is under its minimum %v", s.Pause, s.Min)
		}
	}
	if total < 2*time.Hour-time.Second || total > 2*time.Hour+10*time.Minute {
		t.Errorf("the pauses add up to %v, want about 2h", total)
	}
	if last := plan[len(plan)-1]; last.Kind != kReset {
		t.Errorf("the plan ends with %q, want a reset", last.Kind)
	}
}

func TestBuildPlanShortDurationKeepsMinimums(t *testing.T) {
	plan := buildPlan(scenarios, time.Second)
	for _, s := range plan {
		if s.Kind == kPause && s.Pause != s.Min {
			t.Errorf("pause %v, want its minimum %v", s.Pause, s.Min)
		}
	}
}

func TestPlanKeepsEachScenarioInOrder(t *testing.T) {
	plan := buildPlan(scenarios, time.Hour)
	var names []string
	for _, s := range plan {
		if s.Kind != kPause && s.Kind != kReset && (len(names) == 0 || names[len(names)-1] != s.Name) {
			names = append(names, s.Name)
		}
	}
	if len(names) != len(scenarios) {
		t.Fatalf("scenarios in the plan: %v", names)
	}
	for _, sc := range scenarios {
		// every scenario that sets a service unhealthy or degraded sets it healthy again
		state := map[string]string{}
		for _, s := range sc.Steps {
			if s.Kind == kSet {
				state[s.Service] = s.State
			}
		}
		for svc, st := range state {
			if st != "healthy" {
				t.Errorf("%s leaves %s %s", sc.Name, svc, st)
			}
		}
	}
}

func TestCardOfMatchesIDOrTitle(t *testing.T) {
	cards := []openCard{{Card: "a", ModelID: "other", Entity: "Checkout"}, {Card: "b", ModelID: shop, Entity: "Checkout"}}
	if c, ok := cardOf(cards, "checkout", "Checkout"); !ok || c.Card != "b" {
		t.Errorf("got %v %v", c, ok)
	}
	cards = append(cards, openCard{Card: "t", ModelID: shop, Entity: "Product search", Test: true})
	if _, ok := cardOf(cards, "search", "Product search"); ok {
		t.Error("took a test card for the scenario's")
	}
	if _, ok := cardOf(cards, "search", "Product search"); ok {
		t.Error("found a card of search")
	}
}

// fakeGrafana keeps the maintenance windows by name, as the resource does.
type fakeGrafana struct {
	mu    sync.Mutex
	names []string
	ended []string
}

func (f *fakeGrafana) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/maintenance"):
		list := []map[string]string{}
		for _, n := range f.names {
			list = append(list, map[string]string{"name": n})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"windows": list})
	case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/maintenance"):
		var b struct{ Name, Reason string }
		_ = json.NewDecoder(r.Body).Decode(&b)
		if b.Reason == "" {
			http.Error(w, `{"message":"no reason"}`, 400)
			return
		}
		f.names = append(f.names, b.Name)
		_ = json.NewEncoder(w).Encode(map[string]string{"id": "w" + b.Name})
	case strings.HasSuffix(r.URL.Path, "/end"):
		f.ended = append(f.ended, r.URL.Path)
	default:
		http.NotFound(w, r)
	}
}

func TestSeedMaintenanceIsIdempotent(t *testing.T) {
	f := &fakeGrafana{}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := &client{grafana: srv.URL, auth: basicAuth("admin", "admin"), http: srv.Client()}
	var buf bytes.Buffer
	for range 2 {
		if err := seedMaintenance(context.Background(), c, &printer{w: &buf}, false, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.names) != len(windows) {
		t.Errorf("%d windows after two runs, want %d: %v", len(f.names), len(windows), f.names)
	}
	if strings.Count(buf.String(), "exists") != len(windows) {
		t.Errorf("the second run should find every window:\n%s", buf.String())
	}
}

func TestWindowsCoverTheKinds(t *testing.T) {
	kinds := map[string]int{}
	for _, w := range windows {
		if w.Reason == "" {
			t.Errorf("%s has no reason", w.Name)
		}
		kinds[windowKind(w)]++
	}
	want := map[string]int{"running": 1, "upcoming": 2, "repeating weekly": 1}
	for k, n := range want {
		if kinds[k] != n {
			t.Errorf("%s: %d windows, want %d", k, kinds[k], n)
		}
	}
}

func TestDryRunPrintsThePlanAndChangesNothing(t *testing.T) {
	var out, errs bytes.Buffer
	if err := run(context.Background(), []string{"-dry-run", "-duration", "30m", "-grafana", "http://127.0.0.1:1", "-demo", "http://127.0.0.1:1"}, &out, &errs); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Search index rebuild", "Payment gateway down", "mute", "resolve", "queue to degraded", "reset"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the plan lacks %q:\n%s", want, out.String())
		}
	}
}

func TestOnlyIsChecked(t *testing.T) {
	var out, errs bytes.Buffer
	if err := run(context.Background(), []string{"-only", "everything"}, &out, &errs); err == nil {
		t.Error("an unknown -only was accepted")
	}
}

func TestIncidentWindowsAreMadeOnceByTheirSteps(t *testing.T) {
	f := &fakeGrafana{}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := &client{grafana: srv.URL, auth: basicAuth("admin", "admin"), http: srv.Client()}
	out := &printer{w: &bytes.Buffer{}}
	for i, want := range []bool{true, false} {
		made, err := makeWindow(context.Background(), c, out, searchWindow, false, time.Now())
		if err != nil || made != want {
			t.Fatalf("run %d: made %v, %v; want %v", i, made, err, want)
		}
	}
	if len(f.names) != 1 {
		t.Errorf("windows: %v", f.names)
	}
	n := 0
	for _, s := range buildPlan(scenarios, time.Hour) {
		if s.Kind == kWindow {
			n++
		}
		if s.Kind == kMute && s.For != "recovered" {
			t.Errorf("the mute is for %q, want until it recovers", s.For)
		}
	}
	if n != 2 {
		t.Errorf("%d windows in the plan, want 2", n)
	}
}

// cardsServer answers the cards resource with the given rows.
func cardsServer(t *testing.T, rows string) (*httptest.Server, *client) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/cards") {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(rows))
	}))
	return srv, &client{grafana: srv.URL, http: srv.Client()}
}

func TestNoOpenCardsRefusesARealCardOnly(t *testing.T) {
	plan := []step{{Kind: kWaitCard, Entity: "checkout", Title: "Checkout"}}
	srv, c := cardsServer(t, `[{"card":"t","modelId":"`+shop+`","entity":"Checkout","test":true}]`)
	defer srv.Close()
	if err := noOpenCards(context.Background(), c, plan); err != nil {
		t.Errorf("a test card stopped the run: %v", err)
	}
	srv2, c2 := cardsServer(t, `[{"card":"a","modelId":"`+shop+`","entity":"Checkout"}]`)
	defer srv2.Close()
	if err := noOpenCards(context.Background(), c2, plan); err == nil {
		t.Error("a real open card did not stop the run")
	}
}

func TestWaitCardIgnoresACardOlderThanTheStep(t *testing.T) {
	old := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	srv, c := cardsServer(t, `[{"card":"a","modelId":"`+shop+`","entity":"Checkout","since":"`+old+`"}]`)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := c.waitCard(ctx, step{Entity: "checkout", Title: "Checkout"}, true); err == nil {
		t.Error("an old card satisfied wait-card")
	}
}
