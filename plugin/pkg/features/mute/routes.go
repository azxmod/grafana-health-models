package mute

import (
	"net/http"

	"github.com/azxmod/grafana-health-models/pkg/platform/routes"
)

// Routes mounts Mute's resource.
func (s *Mutes) Routes(mux *http.ServeMux, w routes.Wrap) {
	mux.HandleFunc("GET /mute", w.Reads(s.HandleMute))
	mux.HandleFunc("POST /mute", w.Writes(s.HandleMute))
}
