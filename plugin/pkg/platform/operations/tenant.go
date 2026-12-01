package operations

import "github.com/azxmod/grafana-health-models/pkg/engine/ownership"

// Tenant is the name the organization gave a tenant (docs/contributing/design/state-layout.md), by tenant key: an Azure tenant ID,
// the key a custom model's file names, or healthmodels.DefaultTenant. Azure's own name for the tenant is not stored:
// it is read when the Tenants tab is shown.
type Tenant struct {
	Name       string            `json:"name"`
	LastChange *ownership.Change `json:"lastChange,omitempty"`
}
