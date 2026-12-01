package status

import (
	"context"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// tenantNames is the display name each listed model's tenant has at the model's own source (healthmodels.TenantNamer:
// Azure reads ARM's tenants, best effort), by model ID. A tenant the source doesn't name is left out. Only the tenants
// the models are in come out: ARM lists every tenant the identity can see, which isn't for every viewer.
func (d *Views) tenantNames(ctx context.Context, list []healthmodels.Model) map[string]string {
	read := map[healthmodels.Source]map[string]string{}
	out := map[string]string{}
	for _, m := range list {
		if m.Tenant == "" {
			continue
		}
		src, err := d.Sources.For(m.ID)
		namer, isNamer := src.(healthmodels.TenantNamer)
		if err != nil || !isNamer || !healthmodels.Configured(src) {
			continue
		}
		names, done := read[src]
		if !done {
			names, _ = namer.TenantNames(ctx)
			read[src] = names
		}
		if name := names[m.Tenant]; name != "" {
			out[m.ID] = name
		}
	}
	return out
}
