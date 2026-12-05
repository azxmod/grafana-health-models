package models

import (
	"net/http"

	"github.com/azxmod/grafana-health-models/pkg/platform/routes"
)

// Routes mounts the models' resources.
func (a *API) Routes(mux *http.ServeMux, w routes.Wrap) {
	mux.HandleFunc("GET /model", a.HandleGet)
	mux.HandleFunc("PUT /model", w.Writes(a.HandlePut))
	mux.HandleFunc("POST /model/owner", w.Writes(a.HandleOwner))
}
