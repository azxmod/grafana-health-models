package dsroute

import (
	"context"
	"encoding/json"
	"net/http"
)

// OwnedBy are the models the datasource owns (lower case, as the routes key them).
func (r *Router) OwnedBy(ctx context.Context, uid string) []string {
	r.ensure(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.routes.OwnedBy(uid)
}

// Register is GET /routes?datasource=<uid>: the models the datasource owns, for the datasource's own queries
// (firedAlerts with owned) to leave out the models another datasource reads, alerts and resolves. Like GET snapshot, it
// is read by the datasources' service accounts.
// It is open to any caller of the app's resources, like GET snapshot: the model lists it is drawn from are visible anyway.
func Register(mux *http.ServeMux, r *Router) {
	mux.HandleFunc("GET /routes", func(w http.ResponseWriter, req *http.Request) {
		uid := req.URL.Query().Get("datasource")
		if uid == "" {
			http.Error(w, "datasource is required", http.StatusBadRequest)
			return
		}
		models := r.OwnedBy(req.Context(), uid)
		if models == nil {
			models = []string{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"models": models})
	})
}
