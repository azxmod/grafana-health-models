package catalogs

import (
	"net/http"

	"github.com/azxmod/grafana-health-models/pkg/platform/routes"
)

// Routes mounts the Resource types page's resources.
func (a *API) Routes(mux *http.ServeMux, w routes.Wrap) {
	mux.HandleFunc("GET /resource-types", a.HandleList)
	mux.HandleFunc("GET /resource-types/{file}", a.HandleFile)
	mux.HandleFunc("PUT /resource-types/{name}", w.Writes(a.HandlePut))
	mux.HandleFunc("POST /resource-types/{name}/upload", w.Writes(a.HandleUpload))
	mux.HandleFunc("DELETE /resource-types/{name}", w.Writes(a.HandleReset))
}
