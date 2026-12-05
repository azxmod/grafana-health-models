package status

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestModelStatusFrame(t *testing.T) {
	two := int64(2)
	f := modelStatusFrame([]modelStatusRow{
		{model: healthmodels.Model{ID: "/m/a", Name: "a", Type: "Custom"}, commitments: 2, withAlerts: 3,
			state: "Degraded", activeAlerts: &two, failing: 2},
		{model: healthmodels.Model{ID: "/m/b", Name: "b"}, err: "forbidden"},
	})
	if f.Rows() != 2 || dstest.Col(f, "Type").At(0) != "Custom" || dstest.Col(f, "Entities with alerts").At(0) != int64(3) || dstest.Col(f, "Error").At(1) != "forbidden" ||
		dstest.Col(f, "State").At(0) != "Degraded" || dstest.Col(f, "Active alerts").At(0).(*int64) == nil || *dstest.Col(f, "Active alerts").At(0).(*int64) != 2 || dstest.Col(f, "Active alerts").At(1).(*int64) != nil || dstest.Col(f, "Failing signals").At(0) != int64(2) {
		t.Errorf("model status frame = %v", f)
	}
}
