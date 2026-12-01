package devseed

import (
	"net/http"

	"github.com/azxmod/grafana-health-models/pkg/platform/routes"
)

// Routes mounts the development seed's resource (only where the ini turns it on).
func (a *API) Routes(mux *http.ServeMux, w routes.Wrap) {
	mux.HandleFunc("POST /seed/fast", w.Writes(a.HandleFast))
	mux.HandleFunc("DELETE /seed/fast", w.Writes(a.HandleFast))
}
