package promsources

import (
	"context"
	"net/http"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// prometheusType is the type of Grafana's Prometheus datasource.
const prometheusType = "prometheus"

// Lister reads Grafana's datasources (grafana.Client.Do).
type Lister interface {
	Do(ctx context.Context, method, path string, body, out any) error
}

// Reply is GET prometheus-datasources.
type Reply struct {
	Datasources []healthmodels.QueryDatasource `json:"datasources"`
}

// Register serves GET /prometheus-datasources: the Prometheus datasources of Grafana (UID, name, address), read as the
// app's service account (datasources:read). Only the datasources' own service accounts may ask: the addresses are
// settings of the datasources an ordinary viewer can't read.
func Register(mux *http.ServeMux, c Lister) {
	mux.HandleFunc("GET /prometheus-datasources", func(w http.ResponseWriter, r *http.Request) {
		if !access.DatasourceAccount(backend.UserFromContext(r.Context()), backend.PluginConfigFromContext(r.Context()).OrgID) {
			reply.Fail(w, http.StatusForbidden, "Only the datasource reads the Prometheus datasources.")
			return
		}
		out, err := read(r.Context(), c)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		reply.SendJSON(w, http.StatusOK, Reply{Datasources: out})
	})
}

func read(ctx context.Context, c Lister) ([]healthmodels.QueryDatasource, error) {
	var list []struct {
		UID  string `json:"uid"`
		Name string `json:"name"`
		Type string `json:"type"`
		URL  string `json:"url"`
	}
	if err := c.Do(ctx, http.MethodGet, "/api/datasources", nil, &list); err != nil {
		return nil, err
	}
	out := []healthmodels.QueryDatasource{}
	for _, d := range list {
		if d.Type == prometheusType {
			out = append(out, healthmodels.QueryDatasource{UID: d.UID, Name: d.Name, URL: d.URL})
		}
	}
	return out, nil
}
