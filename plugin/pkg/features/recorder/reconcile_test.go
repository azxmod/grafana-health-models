package recorder

import (
	"errors"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
)

// A settings save makes a new instance every time: the 30-minute read still comes, because the time of the last full
// read is in the database.
func TestReconcileSurvivesNewInstances(t *testing.T) {
	f := newFixture(t)
	f.round(t)
	flip := t0.Add(5 * time.Minute)
	f.src.transitions["web"] = append(f.src.transitions["web"],
		db.Transition{At: flip, Previous: "Healthy", New: "Unhealthy"},
		db.Transition{At: flip.Add(30 * time.Second), Previous: "Unhealthy", New: "Healthy"})
	for i := 1; i <= 31; i++ {
		f.rec = New(f.src, f.d, nil) // a new instance, nothing in memory
		f.now = t0.Add(time.Duration(i) * time.Minute)
		f.rec.now = func() time.Time { return f.now }
		f.round(t)
	}
	got := f.history(t, "web")
	if len(got) != 5 || got[3].New != "Unhealthy" || got[4].New != "Healthy" {
		t.Fatalf("a change that changed back was never read: %+v", got)
	}
}

// A commitment signal the source lists in a state its history doesn't have is read once, not at every look.
func TestSignalOfADisagreeingStateIsNotReadEveryLook(t *testing.T) {
	f := newFixture(t)
	f.src.entities[1].Signals[0].State = "Unknown" // its history says Healthy and Degraded only
	f.round(t)
	reads := f.src.signalReads
	for i := 1; i <= 5; i++ {
		f.now = t0.Add(time.Duration(i) * time.Minute)
		f.round(t)
	}
	if f.src.signalReads != reads {
		t.Errorf("signal reads grew by %d", f.src.signalReads-reads)
	}
	// until its listed state changes
	f.src.entities[1].Signals[0].State = "Unhealthy"
	f.now = t0.Add(10 * time.Minute)
	f.round(t)
	if f.src.signalReads != reads+1 {
		t.Errorf("signal reads = %d, want %d", f.src.signalReads, reads+1)
	}
}

func TestBackoffIsCapped(t *testing.T) {
	f := newFixture(t)
	f.src.historyFail = errors.New("429")
	for i := 0; i < 80; i++ {
		f.now = f.now.Add(20 * time.Minute)
		f.round(t)
	}
	if w := f.rec.next["shop"].Sub(f.now); w <= 0 || w > maxBackoff {
		t.Errorf("wait = %v", w)
	}
}
