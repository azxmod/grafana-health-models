package history

import (
	"context"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"
)

type typedSource struct {
	dstest.Source
	resourceType string
}

func (s typedSource) EntityResource(healthmodels.Entity) (string, string) { return "", s.resourceType }

// The timeline rows' type icon follows the organization's changes: an edited icon, and none for a hidden type.
func TestTypeIconFollowsTheCatalogChanges(t *testing.T) {
	icon := func(settings appdata.AppSettings, typ string) string {
		env := &core.Env{
			Sources: healthmodels.Sources{typedSource{dstest.Source{Prefix: "m/", Model: "shop"}, typ}},
			App:     dstest.Settings(settings),
		}
		return New(env).TypeIcon(context.Background(), "m/shop", healthmodels.Entity{Name: "store"})
	}
	edit := appdata.AppSettings{Catalogs: map[string]appdata.CatalogChanges{
		"azure": {Types: []resourcetypes.Type{
			{Type: "Microsoft.Storage/storageAccounts", Name: "Blob storage", Icon: "folder"},
			{Type: "Microsoft.Cache/redis", Hidden: true},
		}},
	}}
	for name, c := range map[string]struct {
		settings appdata.AppSettings
		typ      string
		want     string
	}{
		"shipped":   {appdata.AppSettings{}, "Microsoft.Storage/storageAccounts", "database"},
		"edited":    {edit, "Microsoft.Storage/storageAccounts", "folder"},
		"hidden":    {edit, "Microsoft.Cache/redis", ""},
		"unchanged": {edit, "Microsoft.Web/sites", "globe"},
	} {
		if got := icon(c.settings, c.typ); got != c.want {
			t.Errorf("%s: icon = %q, want %q", name, got, c.want)
		}
	}
}
