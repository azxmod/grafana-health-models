package graph

import (
	"encoding/json"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// The signal Azure adds to a nested model's entity is named after the nested model.
func TestNestedSignalNamedAfterTheModel(t *testing.T) {
	var e healthmodels.Entity
	if err := json.Unmarshal([]byte(`{"name": "shop", "properties": {"signalGroups": {"external": {"signals": [
		{"signalKind": "External", "name": "nestedhealthmodel-00000000-0000-0000-0000-000000000000"}]}}}}`), &e); err != nil {
		t.Fatal(err)
	}
	if f := signalsFrame(&e, "payments", nil); dstest.Col(f, "Name").At(0) != "payments" || dstest.Col(f, "Type").At(0) != "Nested entity" {
		t.Errorf("nested signal row = %v, %v", dstest.Col(f, "Name").At(0), dstest.Col(f, "Type").At(0))
	}
}
