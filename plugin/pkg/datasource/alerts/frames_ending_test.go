package alerts

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// An incident that is over with no ending from the app's events (the model's own root has no card) recovered; one
// that is open has none; the end the events tell is kept.
func TestAlertsFrameEndingFallback(t *testing.T) {
	end := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	f := alertsFrame("m", []healthmodels.Alert{
		{Fired: end.Add(-time.Hour), Resolved: &end, EntityName: "root", Condition: "Resolved"},
		{Fired: end, EntityName: "open", Condition: "Fired"},
		{Fired: end.Add(-time.Hour), Resolved: &end, EntityName: "paused", Condition: "Resolved", Ending: "paused"},
	})
	ending, _ := f.FieldByName("Ending")
	for i, want := range []string{"recovered", "", "paused"} {
		if got := ending.At(i).(string); got != want {
			t.Errorf("row %d ending = %q, want %q", i, got, want)
		}
	}
	ms, _ := f.FieldByName("firedMs")
	if got := ms.At(1).(int64); got != end.UnixMilli() {
		t.Errorf("firedMs = %d, want %d", got, end.UnixMilli())
	}
	// every row names the model it is of: the drawer's address for a nested entity's incidents
	if m, _ := f.FieldByName("modelId"); m.At(0).(string) != "m" {
		t.Errorf("modelId = %v, want m", m.At(0))
	}
}
