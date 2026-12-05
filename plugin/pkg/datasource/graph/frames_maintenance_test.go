package graph

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// The nodes' maintenance column has the end of the window an entity is in, 0 for the others.
func TestGraphFramesMaintenanceColumn(t *testing.T) {
	var ents []healthmodels.Entity
	var rels []healthmodels.Relationship
	if err := json.Unmarshal([]byte(`[{"name":"web"},{"name":"checkout"},{"name":"payments"},{"name":"search"}]`), &ents); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`[{"properties":{"parentEntityName":"web","childEntityName":"checkout"}},
		{"properties":{"parentEntityName":"web","childEntityName":"search"}},
		{"properties":{"parentEntityName":"checkout","childEntityName":"payments"}}]`), &rels); err != nil {
		t.Fatal(err)
	}
	end := time.Now().Add(time.Hour)
	f := graphFrames("m", ents, rels, nil, nil, map[string]nodeExtras{"payments": {maintenance: end.UnixMilli()}})
	col := -1
	for i, fl := range f[0].Fields {
		if fl.Name == "maintenance" {
			col = i
		}
	}
	if col < 0 || f[0].Fields[col].At(2).(int64) != end.UnixMilli() || f[0].Fields[col].At(0).(int64) != 0 {
		t.Errorf("nodes' maintenance column: %v", col)
	}
}
