package evaluator

import (
	"testing"
	"time"
)

// An alert that is open before a stop is the same alert after it when the entity is in the same state again: the
// timeline shows the stretch as Unknown, but the entity's "changed" (the alert's ID and start) stays.
func TestSameStateAfterAStopKeepsTheEpisode(t *testing.T) {
	store := &fakeStore{}
	f := newEvalFixture(t, store)
	f.value = 2
	f.step() // Unhealthy since f.now
	began := f.now
	for i := 1; i <= 3; i++ {
		f.now = began.Add(time.Duration(i) * seenEvery)
		f.step()
	}
	f.ev.Reset()
	f.now = f.now.Add(10 * time.Minute)
	f.step()
	st, err := f.ev.States(t.Context(), "shop")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"shop", "web"} {
		if st[k].State != "Unhealthy" || !st[k].Changed.Equal(began) {
			t.Errorf("%s: %v since %v, want Unhealthy since %v", k, st[k].State, st[k].Changed, began)
		}
	}
	// the timeline still has the stretch
	if _, tr, _, _ := f.ev.EntityHistory(t.Context(), "shop", "web", began.Add(-time.Second), f.now); len(tr) != 3 || tr[1].NewState != "Unknown" || tr[2].NewState != "Unhealthy" {
		t.Errorf("history = %v", tr)
	}
	// a different state after the stop is a new change at its time
	f.ev.Reset()
	f.now = f.now.Add(10 * time.Minute)
	f.value = 0
	f.step()
	st, _ = f.ev.States(t.Context(), "shop")
	if st["web"].State != "Healthy" || !st["web"].Changed.Equal(f.now) {
		t.Errorf("web = %+v", st["web"])
	}
}

// A change stored after the last mark (within the seconds before a stop) still gets its Unknown, after it.
func TestChangeJustBeforeTheStopStillGetsItsUnknown(t *testing.T) {
	store := &fakeStore{}
	f := newEvalFixture(t, store)
	f.value = 0
	f.step()
	store.seen["shop"] = f.now.Add(-5 * time.Second) // the mark is older than the change stored at f.now
	f.ev.Reset()
	f.now = f.now.Add(10 * time.Minute)
	f.step()
	var got *Change
	for i, c := range store.changes {
		if c.Entity == "web" && c.Signal == "" && c.State == "Unknown" {
			got = &store.changes[i]
		}
	}
	if got == nil || !got.Time.After(f.now.Add(-10*time.Minute)) || got.Time.Sub(f.now.Add(-10*time.Minute)) > time.Millisecond {
		t.Fatalf("unknown change = %+v", got)
	}
}

func TestPendingIsPerModel(t *testing.T) {
	e := &Evaluator{pending: []Change{{Model: "a"}}}
	if !e.pendingForLocked("a") || e.pendingForLocked("b") {
		t.Error("pending for a model")
	}
}
