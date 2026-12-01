package timeline

import (
	"net/http"

	"github.com/azxmod/grafana-health-models/pkg/platform/routes"
)

// Routes mounts the alert timeline's resources.
func (tl *Timeline) Routes(mux *http.ServeMux, w routes.Wrap) {
	mux.HandleFunc("GET /timeline", w.Reads(tl.HandleTimeline))
	mux.HandleFunc("GET /timeline/image", tl.HandleImage)
	mux.HandleFunc("GET /timeline/incidents", tl.HandleIncidents)
	mux.HandleFunc("GET /timeline/incident", tl.HandleIncident)
	mux.HandleFunc("POST /timeline/numbers", tl.HandleNumbers)
	mux.HandleFunc("POST /timeline/acknowledged", w.Reads(tl.HandleAcknowledged))
}
