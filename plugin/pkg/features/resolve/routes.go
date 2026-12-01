package resolve

import (
	"net/http"

	"github.com/azxmod/grafana-health-models/pkg/platform/routes"
)

// Routes mounts the Resolve link's and the alert drawer's resources.
func (s *Resolver) Routes(mux *http.ServeMux, w routes.Wrap) {
	mux.HandleFunc("GET /resolve", w.Reads(s.HandleResolve))
	mux.HandleFunc("POST /resolve", w.Writes(s.HandleResolve))
	mux.HandleFunc("GET /handle", w.Reads(s.HandleAlert))
	mux.HandleFunc("POST /handle", w.Writes(s.HandleAlert))
}
