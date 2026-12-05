package datasource

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// shopSource: web has checkout and search; checkout has payments.
type shopSource struct{ dstest.Source }

func (shopSource) Entities(context.Context, string) ([]healthmodels.Entity, error) {
	var entities []healthmodels.Entity
	err := json.Unmarshal([]byte(`[{"name":"web"},{"name":"checkout"},{"name":"payments"},{"name":"search"}]`), &entities)
	return entities, err
}

func (shopSource) Relationships(context.Context, string) ([]healthmodels.Relationship, error) {
	var rels []healthmodels.Relationship
	err := json.Unmarshal([]byte(`[{"properties":{"parentEntityName":"web","childEntityName":"checkout"}},
		{"properties":{"parentEntityName":"web","childEntityName":"search"}},
		{"properties":{"parentEntityName":"checkout","childEntityName":"payments"}}]`), &rels)
	return rels, err
}

// withWindows is a datasource whose app reports the windows.
func withWindows(ws ...maintenance.Window) *Datasource {
	return ds(core.Env{Sources: healthmodels.Sources{shopSource{dstest.Source{Prefix: "x/", Model: "shop"}}}, Maintenance: dstest.Windows(ws)})
}

func TestMaintenanceNotesAreBandsOnTheEntitiesCovered(t *testing.T) {
	now := time.Now()
	w := maintenance.Window{ID: "w1", Name: "Upgrade", Targets: []maintenance.Target{{ModelID: "x/shop", Entities: []maintenance.TargetEntity{{Name: "checkout"}}}}, Start: now.Add(-time.Hour), End: now.Add(time.Hour), Reason: "DB upgrade"}
	d := withWindows(w, maintenance.Window{ID: "gone", Targets: []maintenance.Target{{ModelID: "x/shop"}}, Start: now.Add(-48 * time.Hour), End: now.Add(-47 * time.Hour)})
	notes := d.MaintenanceNotes(context.Background(), "x/shop", "", now.Add(-2*time.Hour), now)
	got := map[string]healthmodels.Annotation{}
	for _, n := range notes {
		got[n.Entity] = n
	}
	if len(got) != 2 || got["checkout"].Text != "Maintenance Upgrade: DB upgrade" || got["payments"].Tags["kind"] != "maintenance" || !got["payments"].TimeEnd.Equal(w.End) {
		t.Errorf("notes: %+v", notes)
	}
	// An entity filter narrows them; outside the range there are none
	if n := d.MaintenanceNotes(context.Background(), "x/shop", "search", now.Add(-2*time.Hour), now); len(n) != 0 {
		t.Errorf("search: %+v", n)
	}
	if n := d.MaintenanceNotes(context.Background(), "x/shop", "", now.Add(2*time.Hour), now.Add(3*time.Hour)); len(n) != 0 {
		t.Errorf("later: %+v", n)
	}
}

func TestMaintenanceUntilMarksTheEntitiesInAnActiveWindow(t *testing.T) {
	now := time.Now()
	end := now.Add(time.Hour)
	d := withWindows(
		maintenance.Window{ID: "a", Targets: []maintenance.Target{{ModelID: "x/shop", Entities: []maintenance.TargetEntity{{Name: "checkout"}}}}, Start: now.Add(-time.Minute), End: end},
		maintenance.Window{ID: "later", Targets: []maintenance.Target{{ModelID: "x/shop", Entities: []maintenance.TargetEntity{{Name: "search"}}}}, Start: now.Add(time.Hour), End: now.Add(2 * time.Hour)})
	ents, _ := d.Sources.Entities(context.Background(), "x/shop")
	rels, _ := d.Sources.Relationships(context.Background(), "x/shop")
	got := d.MaintenanceUntil(context.Background(), "x/shop", ents, rels)
	if len(got) != 2 || !got["checkout"].Equal(end) || !got["payments"].Equal(end) {
		t.Errorf("in maintenance: %v", got)
	}
}
