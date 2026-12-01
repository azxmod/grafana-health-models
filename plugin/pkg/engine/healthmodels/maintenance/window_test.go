package maintenance

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

var shop = []Edge{{"web", "checkout"}, {"web", "search"}, {"checkout", "payments"}, {"payments", "gateway"}}

// on is a window with one target: the model's listed entities, or the Model without any.
func on(modelID string, entities ...string) Window {
	t := Target{ModelID: modelID}
	for _, e := range entities {
		t.Entities = append(t.Entities, TargetEntity{Name: e})
	}
	return Window{Targets: []Target{t}}
}

func TestWindowCoversTheEntityAndWhatIsBelowIt(t *testing.T) {
	graph := func() ([]Edge, error) { return shop, nil }
	w := on("m1", "checkout")
	for entity, want := range map[string]bool{"checkout": true, "payments": true, "gateway": true, "search": false, "web": false} {
		if got := w.Covers("M1", entity, graph); got != want {
			t.Errorf("Covers(%s) = %v, want %v", entity, got, want)
		}
	}
	if w.Covers("m2", "checkout", graph) {
		t.Error("another model is not covered")
	}
	if w.Covers("m1", "payments", nil) || !w.Covers("m1", "checkout", nil) {
		t.Error("without a graph only the listed entities are covered")
	}
}

func TestWindowEntitiesAreTheListedOnesAndWhatIsBelowThem(t *testing.T) {
	all := []string{"web", "checkout", "payments", "search"}
	if got := on("m1", "checkout").Entities("m1", all, shop); len(got) != 3 || !got["checkout"] || !got["payments"] || !got["gateway"] {
		t.Errorf("entities = %v", got)
	}
	if got := on("m1").Entities("m1", all, shop); len(got) != len(all) {
		t.Errorf("the Model covers %v", got)
	}
}

// A window saved before the fields whole and below were dropped reads as it did: no entities was the Model, listed
// entities covered what is below them.
func TestAnOldRecordWithWholeAndBelowReadsAsBefore(t *testing.T) {
	var w Window
	old := `{"targets":[{"modelId":"m1","whole":true},{"modelId":"m2","below":true,"entities":[{"name":"checkout"}]}]}`
	if err := json.Unmarshal([]byte(old), &w); err != nil {
		t.Fatal(err)
	}
	graph := func() ([]Edge, error) { return shop, nil }
	if !w.Covers("m1", "anything", graph) || !w.Covers("m2", "checkout", graph) || !w.Covers("m2", "gateway", graph) || w.Covers("m2", "search", graph) {
		t.Error("the old record covers something else than it did")
	}
}

func TestWindowWithSeveralTargetsCoversEachOfThem(t *testing.T) {
	graph := func() ([]Edge, error) { return shop, nil }
	w := Window{Targets: []Target{{ModelID: "m1"},
		{ModelID: "m2", Entities: []TargetEntity{{Name: "search"}, {Name: "payments"}}}}}
	for _, c := range []struct {
		model, entity string
		want          bool
	}{{"m1", "anything", true}, {"m2", "search", true}, {"m2", "gateway", true}, {"m2", "checkout", false}, {"m3", "search", false}} {
		if got := w.Covers(c.model, c.entity, graph); got != c.want {
			t.Errorf("Covers(%s, %s) = %v, want %v", c.model, c.entity, got, c.want)
		}
	}
}

func TestWindowOnTheModelReadsNoGraph(t *testing.T) {
	if !on("m1").Covers("m1", "anything", func() ([]Edge, error) { t.Fatal("graph read"); return nil, nil }) {
		t.Error("a model-wide window covers every entity")
	}
}

func TestWindowWithoutAGraphCoversNothingBelow(t *testing.T) {
	if on("m1", "checkout").Covers("m1", "payments", func() ([]Edge, error) { return nil, errors.New("down") }) {
		t.Error("an unreadable graph covers nothing below")
	}
}

func TestWindowEntitiesAndStatus(t *testing.T) {
	all := []string{"web", "checkout", "search", "payments", "gateway"}
	w := on("m1", "payments")
	if got := w.Entities("m1", all, shop); len(got) != 2 || !got["payments"] || !got["gateway"] {
		t.Errorf("entities = %v", got)
	}
	if got := w.Entities("m2", all, shop); len(got) != 0 {
		t.Errorf("another model's entities = %v", got)
	}
	if got := on("m1").Entities("m1", all, shop); len(got) != len(all) {
		t.Errorf("model-wide entities = %v", got)
	}
	now := time.Now()
	w.Start, w.End = now.Add(-time.Minute), now.Add(time.Minute)
	if w.Status(now) != "active" || w.Status(now.Add(2*time.Minute)) != "past" || w.Status(now.Add(-2*time.Minute)) != "upcoming" {
		t.Error("status")
	}
}

func TestWindowSummaryAndDetail(t *testing.T) {
	shopT := Target{ModelID: "a", Model: "example-shop"}
	online := Target{ModelID: "b", Model: "online-shop", Entities: []TargetEntity{{Name: "storage", Title: "Storage"}, {Name: "q"}}}
	for _, c := range []struct {
		w    Window
		want string
	}{
		{Window{Targets: []Target{shopT}}, "example-shop"},
		{Window{Targets: []Target{online}}, "online-shop: Storage, q"},
		{Window{Targets: []Target{shopT, online}}, "example-shop, online-shop: Storage, q"},
		{Window{Targets: []Target{shopT, online, {ModelID: "c"}}}, "example-shop, online-shop, c: Storage, q"},
	} {
		if got := c.w.Summary(); got != c.want {
			t.Errorf("Summary = %q, want %q", got, c.want)
		}
	}
	if got := (Window{Targets: []Target{shopT, online}}).Detail(); got != "example-shop: all entities\nonline-shop: Storage, q" {
		t.Errorf("Detail = %q", got)
	}
}
