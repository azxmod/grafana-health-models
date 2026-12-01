package healthmodels

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// A list of entities as the Health Models API returns it (an anonymized, trimmed copy of a test model's) decodes
// into the shared types, the roll-up rule with its thresholds too.
func TestEntitiesDecode(t *testing.T) {
	data, err := os.ReadFile("testdata/entities.json")
	if err != nil {
		t.Fatal(err)
	}
	var list struct {
		Value []Entity `json:"value"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	entities := list.Value
	if len(entities) != 4 {
		t.Fatalf("%d entities", len(entities))
	}
	if d := entities[0].Properties.SignalGroups.Dependencies; d == nil || d.AggregationType != "WorstOf" || d.Unit != "" ||
		d.DegradedThreshold != nil {
		t.Errorf("%s's roll-up = %+v", entities[0].Name, d)
	}
	var api *Entity
	for i := range entities {
		if entities[i].Name == "orders-api" {
			api = &entities[i]
		}
	}
	if api == nil {
		t.Fatal("no orders-api")
	}
	d := api.Properties.SignalGroups.Dependencies
	if d == nil || d.AggregationType != "MinHealthy" || d.Unit != "Percentage" || d.DegradedThreshold == nil ||
		*d.DegradedThreshold != 100 || d.UnhealthyThreshold == nil || *d.UnhealthyThreshold != 50 || !d.IgnoresUnknown() {
		t.Errorf("orders-api's roll-up = %+v", d)
	}
	if len(api.Properties.SignalGroups.AllSignals()) == 0 || api.Properties.SignalGroups.Datasources != nil {
		t.Errorf("orders-api's signals: %+v", api.Properties.SignalGroups)
	}
}

func TestParseDuration(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"PT1M": time.Minute, "PT30S": 30 * time.Second, "PT1H30M": 90 * time.Minute, "P1D": 24 * time.Hour,
		"P1DT12H": 36 * time.Hour, "PT0S": 0,
	} {
		if got, ok := ParseDuration(in); !ok || got != want {
			t.Errorf("ParseDuration(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "P", "PT", "PT5X", "P1W", "5m", "PT1.5M", "-PT1M"} {
		if got, ok := ParseDuration(in); ok {
			t.Errorf("ParseDuration(%q) = %v; want not ok", in, got)
		}
	}
}

func TestSignalInfoOfADatasourceQuery(t *testing.T) {
	s := Signal{SignalKind: SignalKindDatasourceQuery, Datasource: &DatasourceRef{Type: "prometheus", UID: "prom"},
		Query: json.RawMessage(`{"expr":"up","instant":true}`), Reducer: "max", SignalQuery: SignalQuery{RefreshInterval: "PT5M"}}
	want := "**Datasource:** prometheus (`prom`)\n\n**Query:**\n```json\n{\n  \"expr\": \"up\",\n  \"instant\": true\n}\n```\n\n" +
		"**Reduced by:** max\n\n**Evaluated every:** 5 min"
	if got := SignalInfo(s); got != want {
		t.Errorf("SignalInfo:\n%s\nwant:\n%s", got, want)
	}
	// No type, no reducer (the default)
	s.Datasource, s.Reducer = &DatasourceRef{UID: "prom"}, ""
	want = "**Datasource:** `prom`\n\n**Query:**\n```json\n{\n  \"expr\": \"up\",\n  \"instant\": true\n}\n```\n\n**Evaluated every:** 5 min"
	if got := SignalInfo(s); got != want {
		t.Errorf("SignalInfo without type and reducer:\n%s\nwant:\n%s", got, want)
	}
	if SignalKindLabel(SignalKindDatasourceQuery) != "Datasource query" {
		t.Error("SignalKindLabel")
	}
}
