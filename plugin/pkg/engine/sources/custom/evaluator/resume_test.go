package evaluator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
)

// A model that was not evaluated for a while (the plugin was stopped) is Unknown from its last evaluation until the
// first new states, as Azure shows a gap.
func TestStopLeavesAnUnknownStretch(t *testing.T) {
	store := &fakeStore{}
	f := newEvalFixture(t, store)
	f.value = 0
	f.step() // Healthy everywhere, stored
	start := f.now
	for i := 1; i <= 3; i++ { // marks while running
		f.now = start.Add(time.Duration(i) * seenEvery)
		f.step()
	}
	last := f.now
	if store.seen["shop"] != last {
		t.Fatalf("mark = %v, want %v", store.seen["shop"], last)
	}
	if es := store.entities["shop"]; len(es) != 2 || es[1].Name != "web" || es[1].Parent != "shop" {
		t.Errorf("entities = %+v", es)
	}
	n := len(store.changes)
	// A short stop (a settings save): no gap
	f.ev.Reset()
	f.now = last.Add(5 * time.Second)
	f.step()
	if len(store.changes) != n {
		t.Fatalf("a short stop stored %v", store.changes[n:])
	}
	last = store.seen["shop"]
	// A long stop, with the latency now Unhealthy
	f.ev.Reset()
	f.now = last.Add(10 * time.Minute)
	f.value = 2
	f.step()
	got := map[string][]Change{}
	for _, c := range store.changes[n:] {
		got[c.Entity+"/"+c.Signal] = append(got[c.Entity+"/"+c.Signal], c)
	}
	for _, k := range []string{"web/latency", "web/", "shop/"} {
		cs := got[k]
		if len(cs) != 2 || cs[0].State != "Unknown" || !cs[0].Time.Equal(last) || cs[0].Reason != "not evaluated" || cs[0].Previous != "Healthy" ||
			cs[1].Previous != "Unknown" || cs[1].State != "Unhealthy" || !cs[1].Time.Equal(f.now) {
			t.Errorf("%s: %+v", k, cs)
		}
	}
	// The history shows the stretch
	from, tr, end, _ := f.ev.EntityHistory(context.Background(), "shop", "web", last.Add(-time.Second), f.now)
	if from != "Healthy" || len(tr) != 2 || tr[0].NewState != "Unknown" || end != "Unhealthy" {
		t.Errorf("history = %s %v %s", from, tr, end)
	}
	// Another restart right away adds nothing more
	m := len(store.changes)
	f.ev.Reset()
	f.now = f.now.Add(time.Second)
	f.step()
	if len(store.changes) != m {
		t.Errorf("stored %v", store.changes[m:])
	}
}

func TestUnreadableMarkKeepsTheModelNotReady(t *testing.T) {
	store := &fakeStore{unreadable: true}
	f := newEvalFixture(t, store)
	f.step()
	if _, err := f.ev.States(context.Background(), "shop"); err == nil || errors.Is(err, custom.ErrNotReady) {
		t.Errorf("States: %v", err)
	}
}
