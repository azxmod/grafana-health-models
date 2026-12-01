package status

import (
	"context"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestMaintenanceWindowsListsActiveThenUpcomingThenPast(t *testing.T) {
	now := time.Now()
	h := func(d time.Duration) time.Time { return now.Add(d) }
	v := New(&core.Env{Sources: healthmodels.Sources{dstest.Source{Prefix: "x/", Model: "shop"}}, Maintenance: dstest.Windows{
		{ID: "p1", Targets: []maintenance.Target{{ModelID: "x/shop", Model: "shop"}}, Start: h(-5 * time.Hour), End: h(-4 * time.Hour), Name: "Old one", Reason: "old"},
		{ID: "u2", Name: "Checkout work", Targets: []maintenance.Target{{ModelID: "x/shop", Entities: []maintenance.TargetEntity{{Name: "checkout", Title: "Checkout"}}}}, Start: h(3 * time.Hour), End: h(4 * time.Hour)},
		{ID: "a", Targets: []maintenance.Target{{ModelID: "x/shop", Model: "shop"}}, Start: h(-time.Hour), End: h(time.Hour), By: "ann"},
		{ID: "u1", Targets: []maintenance.Target{{ModelID: "x/shop", Model: "shop", Entities: []maintenance.TargetEntity{{Name: "search"}}}}, Start: h(time.Hour), End: h(2 * time.Hour)},
		{ID: "p2", Targets: []maintenance.Target{{ModelID: "x/shop", Model: "shop"}}, Start: h(-3 * time.Hour), End: h(-2 * time.Hour)},
	}})
	frames, err := v.maintenanceWindows(context.Background(), core.Query{ModelID: "x/shop"}, backend.DataQuery{})
	if err != nil || len(frames) != 1 {
		t.Fatalf("frames %v, err %v", frames, err)
	}
	f := frames[0]
	col := func(name string) int {
		for i, fl := range f.Fields {
			if fl.Name == name {
				return i
			}
		}
		t.Fatalf("no %s column", name)
		return -1
	}
	var got, scopes, names []string
	for i := 0; i < f.Rows(); i++ {
		got = append(got, f.Fields[col("status")].At(i).(string))
		scopes = append(scopes, f.Fields[col("scope")].At(i).(string))
		names = append(names, f.Fields[col("name")].At(i).(string))
	}
	want := []string{"active", "upcoming", "upcoming", "past", "past"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("statuses %v, want %v", got, want)
		}
	}
	if scopes[0] != "shop" || scopes[1] != "shop: search" || scopes[2] != "x/shop: Checkout" {
		t.Errorf("scopes: %v", scopes)
	}
	if f.Fields[col("by")].At(0) != "ann" || f.Fields[col("reason")].At(4) != "old" {
		t.Errorf("by/reason: %v %v", f.Fields[col("by")].At(0), f.Fields[col("reason")].At(4))
	}
	// The name; a window saved without one is called by its reason's first line (here none: empty)
	if names[2] != "Checkout work" || names[4] != "Old one" {
		t.Errorf("names: %v", names)
	}
	// A blank model, and a model no source here serves, list nothing (the app's list is every model's)
	for _, id := range []string{"", "other/shop"} {
		fs, err := v.maintenanceWindows(context.Background(), core.Query{ModelID: id}, backend.DataQuery{})
		if err != nil || len(fs) != 1 || fs[0].Rows() != 0 {
			t.Errorf("model %q: %d frames, %d rows, err %v; want an empty frame", id, len(fs), fs[0].Rows(), err)
		}
	}
}
