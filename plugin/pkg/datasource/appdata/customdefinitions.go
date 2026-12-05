package appdata

import (
	"context"
	"net/http"

	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
)

// CustomDefinitions reads the custom models made through the API from the app (GET custom/definitions,
// pkg/features/custommodels), as the datasource's service account: the datasource has no database of its own.
type CustomDefinitions struct {
	HTTP    *http.Client
	Grafana Endpoint
}

var _ custom.StoredModels = (*CustomDefinitions)(nil)

func (c *CustomDefinitions) StoredModels(ctx context.Context) ([]custom.Stored, error) {
	var out struct {
		Models []custom.Stored `json:"models"`
	}
	err := getJSON{HTTP: c.HTTP, Grafana: c.Grafana, Path: Resource("custom/definitions"), Limit: 32 << 20,
		Prefix: "reading the custom models made through the API: "}.get(ctx, &out)
	return out.Models, err
}
