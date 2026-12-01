package tenants

import (
	"net/http"

	"github.com/azxmod/grafana-health-models/pkg/platform/routes"
)

// Routes mounts the Tenants tab's resources.
func (a *API) Routes(mux *http.ServeMux, w routes.Wrap) {
	mux.HandleFunc("GET /tenants", a.HandleList)
	mux.HandleFunc("PUT /tenants", w.Writes(a.HandlePut))
}
