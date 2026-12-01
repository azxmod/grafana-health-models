package states

import (
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestWorstOf(t *testing.T) {
	at := func(m int) time.Time { return time.Date(2026, 10, 21, 10, m, 0, 0, time.UTC) }
	a := []healthmodels.SignalPoint{{OccurredAt: at(0), HealthState: "Healthy"}, {OccurredAt: at(10), HealthState: "Unhealthy"}, {OccurredAt: at(20), HealthState: "Healthy"}}
	b := []healthmodels.SignalPoint{{OccurredAt: at(5), HealthState: "Degraded"}, {OccurredAt: at(15), HealthState: "Healthy"}}
	unknown := []healthmodels.SignalPoint{{OccurredAt: at(0), HealthState: "Unknown"}}

	got := WorstOf([][]healthmodels.SignalPoint{a, b, unknown})
	want := []healthmodels.SignalPoint{
		{OccurredAt: at(0), HealthState: "Healthy"},    // Unknown ranks below a known state
		{OccurredAt: at(5), HealthState: "Degraded"},   // b starts degraded
		{OccurredAt: at(10), HealthState: "Unhealthy"}, // a turns unhealthy
		{OccurredAt: at(20), HealthState: "Healthy"},   // b recovered at 15 while a was still unhealthy
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if !got[i].OccurredAt.Equal(want[i].OccurredAt) || got[i].HealthState != want[i].HealthState {
			t.Errorf("point %d = %v %s, want %v %s", i, got[i].OccurredAt, got[i].HealthState, want[i].OccurredAt, want[i].HealthState)
		}
	}
	if got := WorstOf([][]healthmodels.SignalPoint{unknown}); len(got) != 1 || got[0].HealthState != "Unknown" {
		t.Errorf("only unknown = %v", got)
	}
	var states []string
	for _, p := range BestOf([][]healthmodels.SignalPoint{a, b, unknown}) {
		states = append(states, p.OccurredAt.Format("04")+" "+p.HealthState)
	}
	// a is healthy at 0, b degraded from 5 while a is still healthy, a unhealthy at 10 while b is degraded,
	// b healthy at 15
	if got, want := strings.Join(states, ", "), "00 Healthy, 10 Degraded, 15 Healthy"; got != want {
		t.Errorf("best of = %s, want %s", got, want)
	}
}
