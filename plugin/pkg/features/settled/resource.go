package settled

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// maxBody bounds a PUT: a window of signal points is a few hundred KB at most.
const maxBody = 32 << 20

func dbKey(k Key) db.SettledKey {
	return db.SettledKey{Source: k.Source, Model: k.Model, Entity: k.Entity, Signal: k.Signal, Kind: k.Kind, Version: k.Version}
}

// Register serves GET /settled?source&model&entity&signal&kind&version&from&to (RFC 3339; the windows that start in
// [from, to)) and PUT /settled (PutRequest). database is taken at each call: it may still be opening. now is the time
// a stored window is stamped with.
func Register(mux *http.ServeMux, database func() (*db.DB, error), now func() time.Time) {
	mux.HandleFunc("GET /settled", func(w http.ResponseWriter, r *http.Request) {
		if !datasourceOnly(w, r) {
			return
		}
		q := r.URL.Query()
		from, err1 := time.Parse(time.RFC3339Nano, q.Get("from"))
		to, err2 := time.Parse(time.RFC3339Nano, q.Get("to"))
		if err1 != nil || err2 != nil {
			http.Error(w, "from and to (RFC 3339) are required", http.StatusBadRequest)
			return
		}
		d, err := database()
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		key := Key{q.Get("source"), q.Get("model"), q.Get("entity"), q.Get("signal"), q.Get("kind"), q.Get("version")}
		ws, err := d.SettledWindows(r.Context(), dbKey(key), from, to)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		out := GetReply{Windows: make([]Window, len(ws))}
		for i, x := range ws {
			out.Windows[i] = Window{Start: x.Start, End: x.End, Body: json.RawMessage(x.Body)}
		}
		reply.SendJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("PUT /settled", func(w http.ResponseWriter, r *http.Request) {
		if !datasourceOnly(w, r) {
			return
		}
		var in PutRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&in); err != nil {
			http.Error(w, "the body is not a settled write: "+err.Error(), http.StatusBadRequest)
			return
		}
		d, err := database()
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		ws := make([]db.SettledWindow, len(in.Windows))
		for i, x := range in.Windows {
			ws[i] = db.SettledWindow{Start: x.Start, End: x.End, Body: string(x.Body)}
		}
		if err := d.SaveSettled(r.Context(), dbKey(in.Key), ws, now()); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		reply.SendJSON(w, http.StatusOK, map[string]int{"stored": len(ws)})
	})
}

func datasourceOnly(w http.ResponseWriter, r *http.Request) bool {
	if access.DatasourceAccount(backend.UserFromContext(r.Context()), backend.PluginConfigFromContext(r.Context()).OrgID) {
		return true
	}
	reply.Fail(w, http.StatusForbidden, "Only the datasource reads and writes the settled reads.")
	return false
}
