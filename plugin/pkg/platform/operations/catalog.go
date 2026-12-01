package operations

import (
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
)

// The resource type catalogs in the operations (docs/contributing/design/resource-types.md): the state keeps the organization's
// changes only, one document per catalog; the shipped rows are the plugin's.

// Catalog is one catalog's stored changes: for a provider the rows that differ from the shipped ones (edited,
// added, hidden), for custom all its rows.
type Catalog struct {
	Types      []resourcetypes.Type `json:"types,omitempty"`
	LastChange *ownership.Change    `json:"lastChange,omitempty"`
}
