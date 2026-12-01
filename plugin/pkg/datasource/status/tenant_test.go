package status

import (
	"context"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// inTenant is a source whose one model lives in a tenant it can name (Azure's shape), and whose ARM names two tenants.
type inTenant struct{ dstest.Source }

func (s inTenant) Models(context.Context) ([]healthmodels.Model, error) {
	return []healthmodels.Model{{ID: s.Prefix + s.Model, Name: s.Model, Tenant: "tenant-a", ScopeLabel: "Subscription", Scope: "sub-1"}}, nil
}

func (inTenant) TenantNames(context.Context) (map[string]string, error) {
	return map[string]string{"tenant-a": "Contoso", "tenant-other": "Another organization"}, nil
}

// The model list and status rows carry the model's tenant key ("default" without one), the subscription, and the name
// Azure has for the tenant, only for tenants the models are in.
func TestModelListAndStatusCarryTheTenant(t *testing.T) {
	d := New(&core.Env{Sources: healthmodels.Sources{
		inTenant{dstest.Source{Prefix: "/azure/", Model: "shop"}},
		dstest.Source{Prefix: "custom/", Model: "demo"},
	}})
	col := func(query, field string) map[string]string {
		t.Helper()
		r := dstest.Query(t, d.Handlers(), query)
		if r.Error != nil || len(r.Frames) != 1 {
			t.Fatalf("%s: %v, %d frames", query, r.Error, len(r.Frames))
		}
		f := r.Frames[0]
		out := map[string]string{}
		at := func(name string, i int) string {
			if fld, _ := f.FieldByName(name); fld != nil {
				v, _ := fld.At(i).(string)
				return v
			}
			return ""
		}
		for i := 0; i < f.Rows(); i++ {
			id := at("value", i)
			if id == "" {
				id = at("id", i)
			}
			out[id] = at(field, i)
		}
		return out
	}
	list := `{"queryType":"modelList"}`
	if got := col(list, "tenant"); got["/azure/shop"] != "tenant-a" || got["custom/demo"] != "default" {
		t.Errorf("modelList tenant = %v", got)
	}
	if got := col(list, "tenantName"); got["/azure/shop"] != "Contoso" || got["custom/demo"] != "" {
		t.Errorf("modelList tenantName = %v", got)
	}
	status := `{"queryType":"modelStatus"}`
	if got := col(status, "Tenant"); got["/azure/shop"] != "tenant-a" || got["custom/demo"] != "default" {
		t.Errorf("modelStatus Tenant = %v", got)
	}
	if got := col(status, "Scope"); got["/azure/shop"] != "sub-1" || got["custom/demo"] != "" {
		t.Errorf("modelStatus Scope = %v", got)
	}
	if got := col(status, "Scope label"); got["/azure/shop"] != "Subscription" || got["custom/demo"] != "" {
		t.Errorf("modelStatus Scope label = %v", got)
	}
	if got := col(status, "Tenant name"); got["/azure/shop"] != "Contoso" || got["custom/demo"] != "" {
		t.Errorf("modelStatus Tenant name = %v", got)
	}
}
