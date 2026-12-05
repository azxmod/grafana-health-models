package states

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// The share depends on the window and leaves Unknown time out: the same entity reads 100 over the last day (the
// Unknown stretch is no data) and less over a week that holds an Unhealthy day.
func TestAchievedWindowAndUnknown(t *testing.T) {
	to := time.Date(2026, 1, 8, 0, 0, 0, 0, time.UTC)
	tr := []healthmodels.Transition{
		{OccurredAt: to.Add(-6 * 24 * time.Hour), NewState: "Unhealthy"},
		{OccurredAt: to.Add(-5 * 24 * time.Hour), NewState: "Healthy"},
		{OccurredAt: to.Add(-12 * time.Hour), NewState: "Unknown"},
		{OccurredAt: to.Add(-6 * time.Hour), NewState: "Healthy"},
	}
	day, _ := StateDurations(to.Add(-24*time.Hour), to, "Healthy", tr, nil).Achieved()
	week, _ := StateDurations(to.Add(-7*24*time.Hour), to, "Healthy", tr, nil).Achieved()
	if day != 100 || week >= 100 {
		t.Errorf("24 h = %v, 7 d = %v; want 100 and below 100", day, week)
	}
}

func TestStateDurationsAndAchieved(t *testing.T) {
	from := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	at := func(h int) time.Time { return from.Add(time.Duration(h) * time.Hour) }
	transitions := []healthmodels.Transition{
		{OccurredAt: at(2), NewState: "Degraded"},
		{OccurredAt: at(3), NewState: "Healthy"},
		{OccurredAt: at(6), NewState: "Unknown"},
	}
	st := StateDurations(from, at(10), "Healthy", transitions, nil)
	if st["Healthy"] != 5*time.Hour || st["Degraded"] != time.Hour || st["Unknown"] != 4*time.Hour {
		t.Fatalf("durations = %v", st)
	}
	// Degraded isn't downtime and the 4h unknown don't count: 6h known, none unhealthy
	if got, ok := st.Achieved(); !ok || got != 100 {
		t.Errorf("achieved = %v, %v, want 100 %%", got, ok)
	}
	// 1h unhealthy out of 6h known
	down := StateDurations(from, at(6), "Healthy", []healthmodels.Transition{{OccurredAt: at(2), NewState: "Unhealthy"}, {OccurredAt: at(3), NewState: "Degraded"}}, nil)
	if got, ok := down.Achieved(); !ok || got != 83.33 {
		t.Errorf("achieved with 1h unhealthy = %v, %v, want 83.33 %%", got, ok)
	}
	if _, ok := StateDurations(from, at(1), "Unknown", nil, nil).Achieved(); ok {
		t.Error("only unknown time should have no achieved value")
	}
}

func TestStateDurationsLeaveOutTheExcludedIntervals(t *testing.T) {
	from := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	at := func(h int) time.Time { return from.Add(time.Duration(h) * time.Hour) }
	transitions := []healthmodels.Transition{{OccurredAt: at(2), NewState: "Unhealthy"}, {OccurredAt: at(5), NewState: "Healthy"}}
	// Overlapping intervals count once; the one over the Unhealthy hours takes them out of the objective
	excluded := []Interval{{at(2), at(4)}, {at(3), at(4)}, {at(8), at(20)}}
	st := StateDurations(from, at(10), "Healthy", transitions, excluded)
	if st["Healthy"] != 5*time.Hour || st["Unhealthy"] != time.Hour {
		t.Fatalf("durations = %v", st)
	}
	if got, _ := st.Achieved(); got != 83.33 {
		t.Errorf("achieved = %v, want 83.33", got)
	}
	// A window over all the downtime: it didn't count
	down := StateDurations(from, at(10), "Healthy", transitions, []Interval{{at(2), at(5)}})
	if got, _ := down.Achieved(); got != 100 {
		t.Errorf("achieved with the downtime left out = %v, want 100", got)
	}
	if got := LeftOut(from, at(10), excluded); got != 4*time.Hour {
		t.Errorf("left out = %v, want 4h (2h merged, 2h of 12h inside the range)", got)
	}
}
