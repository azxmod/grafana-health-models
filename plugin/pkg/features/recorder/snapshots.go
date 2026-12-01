package recorder

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// SnapshotReply is the answer of GET snapshot: the document the poll stored (opaque here: the source's own) and when
// it was read.
type SnapshotReply struct {
	Body   json.RawMessage `json:"body"`
	ReadAt time.Time       `json:"readAt"`
}

// RegisterSnapshots is GET /snapshot?kind&model: what the poll stored of a source, for the datasource to answer the
// current-state queries from. 404 when nothing is stored (the source then reads itself). Anyone who can use the app
// can read it, as the states are on every dashboard.
func RegisterSnapshots(mux *http.ServeMux, database func() (*db.DB, error)) {
	mux.HandleFunc("GET /snapshot", func(w http.ResponseWriter, r *http.Request) {
		kind := r.URL.Query().Get("kind")
		if kind == "" {
			http.Error(w, "kind is required", http.StatusBadRequest)
			return
		}
		d, err := database()
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		s, ok, err := d.Snapshot(r.Context(), kind, r.URL.Query().Get("model"))
		if err == nil && !ok {
			http.NotFound(w, r)
			return
		}
		reply.WriteJSON(w, SnapshotReply{Body: json.RawMessage(s.Body), ReadAt: s.ReadAt}, err)
	})
}
