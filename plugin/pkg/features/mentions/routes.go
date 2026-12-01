package mentions

import (
	"net/http"

	"github.com/azxmod/grafana-health-models/pkg/platform/routes"
)

// Routes mounts the tag list of a team's mentions.
func (a *API) Routes(mux *http.ServeMux, w routes.Wrap) {
	mux.HandleFunc("GET /teams/{id}/tags", w.Reads(a.HandleTags))
}
