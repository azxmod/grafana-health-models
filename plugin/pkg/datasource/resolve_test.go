package datasource

import (
	"context"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// A path id ("shop|gateway") is the entity in the model the nesting entity nests, so every view answers for it; the
// query remembers the model it was asked in.
func TestResolvePathIDs(t *testing.T) {
	env := &core.Env{Sources: healthmodels.Sources{
		nestingSource{dstest.Source{Prefix: "/", Model: "shop"}, "other/payments"}, dstest.Source{Prefix: "other/", Model: "payments"}}}
	ctx := context.Background()
	if m, e, err := env.ResolveEntity(ctx, "/shop", "shop|gateway"); err != nil || m != "other/payments" || e != "gateway" {
		t.Errorf("shop|gateway = %q %q %v", m, e, err)
	}
	if m, e, err := env.ResolveEntity(ctx, "/shop", "checkout"); err != nil || m != "/shop" || e != "checkout" {
		t.Errorf("a plain name = %q %q %v", m, e, err)
	}
	// Ids that lead nowhere say so: an entity that nests nothing, and a "+N more" card
	if _, _, err := env.ResolveEntity(ctx, "/shop", "web|gateway"); err == nil {
		t.Error("an entity that nests nothing resolved")
	}
	if _, _, err := env.ResolveEntity(ctx, "/shop", healthmodels.MoreKey("shop")); err == nil {
		t.Error("a +N more card resolved to an entity")
	}
	q, err := env.ResolvePaths(ctx, core.Query{ModelID: "/shop", Entity: "shop|gateway", Entities: []string{"shop|gateway", "shop|checkout"}})
	if err != nil || q.ModelID != "other/payments" || q.Entity != "gateway" || q.ViaModel != "/shop" || q.Entities[0] != "gateway" || q.Entities[1] != "checkout" {
		t.Errorf("query = %+v %v", q, err)
	}
	// Entities of more than one model, or a plain name after a path, are refused
	if _, err := env.ResolvePaths(ctx, core.Query{ModelID: "/shop", Entities: []string{"shop|gateway", "db"}}); err == nil {
		t.Error("a plain name after a path was accepted")
	}
	if _, err := env.ResolvePaths(ctx, core.Query{ModelID: "/shop", Entities: []string{"db", "shop|gateway"}}); err == nil {
		t.Error("a path after a plain name was accepted")
	}
	if q, err := env.ResolvePaths(ctx, core.Query{ModelID: "/shop", Entity: "checkout"}); err != nil || q.ViaModel != "" || q.ModelID != "/shop" {
		t.Errorf("a plain query moved: %+v %v", q, err)
	}
}
