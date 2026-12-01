package alerts

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestIncidentCountsFrameCountsPerDayAndSeverity(t *testing.T) {
	from := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	to := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	rows := []healthmodels.Alert{
		{Fired: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC), Severity: "Sev1"},
		{Fired: time.Date(2026, 11, 22, 1, 0, 0, 0, time.UTC), Severity: "Sev1"},
		{Fired: time.Date(2026, 11, 22, 23, 0, 0, 0, time.UTC), Severity: "Sev3"},
		{Fired: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), Severity: "Sev1"},
	}
	f := incidentCountsFrame(rows, from, to, time.UTC)
	if dstest.Col(f, "time").Len() != 4 {
		t.Fatalf("days = %d, want 4", dstest.Col(f, "time").Len())
	}
	sev1, sev3 := dstest.Col(f, "Sev1"), dstest.Col(f, "Sev3")
	for i, want := range []int64{1, 0, 1, 0} {
		if got := sev1.At(i).(int64); got != want {
			t.Errorf("Sev1 day %d = %d, want %d", i, got, want)
		}
	}
	if got := sev3.At(2).(int64); got != 1 {
		t.Errorf("Sev3 on the 22nd = %d, want 1", got)
	}
}
