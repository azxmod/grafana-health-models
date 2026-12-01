package alerts

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
)

func TestCommitmentsFrame(t *testing.T) {
	var e healthmodels.Entity
	if err := json.Unmarshal([]byte(`{"name": "orders-db", "properties": {"displayName": "Orders Database",
		"healthObjective": 99.5, "healthState": "Healthy", "tags": {"team": "data"}}}`), &e); err != nil {
		t.Fatal(err)
	}
	alerts := []healthmodels.Alert{
		{EntityName: "orders-db", Condition: "Fired"}, {EntityName: "orders-db", Condition: "Resolved"}, {EntityName: "other", Condition: "Fired"},
	}
	c := commitmentsFrame([]healthmodels.Entity{e}, map[string]states.StateTimes{"orders-db": {"Healthy": 3 * time.Hour, "Unhealthy": time.Hour}}, alerts, nil)
	if got := *dstest.Col(c, "Achieved").At(0).(*float64); got != 75 {
		t.Errorf("commitment achieved = %v, want 75 (1h unhealthy of 4h)", got)
	}
	if got := dstest.Col(c, "Objective").At(0).(string); got != "Missed" {
		t.Errorf("objective = %q, want Missed (75 %% < 99.5 %%)", got)
	}
	if got := *dstest.Col(c, "Unhealthy").At(0).(*float64); got != 3600 {
		t.Errorf("commitment unhealthy = %v s, want 3600", got)
	}
	if got := dstest.Col(c, "Active alerts").At(0).(int64); got != 1 {
		t.Errorf("commitment active alerts = %d, want 1", got)
	}
	if got := dstest.Col(c, "Raised alerts").At(0).(int64); got != 2 {
		t.Errorf("commitment raised alerts = %d, want 2 (one firing, one resolved)", got)
	}
}
