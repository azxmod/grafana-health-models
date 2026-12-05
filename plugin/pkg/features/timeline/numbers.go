package timeline

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// maxNumbered is how many incidents one request may number; numberTimeout is how long the numbering of a list may take
// (a number is made at once, a database that doesn't answer leaves the rest without).
const (
	maxNumbered   = 1000
	numberTimeout = 5 * time.Second
)

// NumberRequest names the incidents of a model to number: the entity and when it fired, in milliseconds.
type NumberRequest struct {
	Model     string `json:"model"`
	Incidents []struct {
		Entity string `json:"entity"`
		Fired  int64  `json:"fired"`
	} `json:"incidents"`
}

// HandleNumbers is POST timeline/numbers: the numbers of the incidents the datasource lists (the Alerts page's Firing and
// History), made when they have none, so every incident has one whether or not a card was posted for it. The answer is the
// numbers in the order asked, 0 for one that can't be numbered. One request per query; the key is the same as the
// notifier's, so the number a card later gets is this one. Only the datasource's service account (and Admins) may ask:
// a number is never given back, so a viewer must not burn them. It doesn't wait for the state's lock (a number is made by
// a unique key and an insert that ignores a duplicate, whichever instance asks); it needs the database only.
func (t *Timeline) HandleNumbers(w http.ResponseWriter, r *http.Request) {
	u := backend.UserFromContext(r.Context())
	if !access.IsAdmin(u) && !access.DatasourceAccount(u, backend.PluginConfigFromContext(r.Context()).OrgID) {
		reply.Fail(w, http.StatusForbidden, "Only the plugin's datasource numbers incidents.")
		return
	}
	var req NumberRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil || req.Model == "" || len(req.Incidents) > maxNumbered {
		reply.Fail(w, http.StatusBadRequest, "Name the model and up to 1000 incidents (entity, fired).")
		return
	}
	d, err := t.Store.H()
	if err != nil {
		reply.Fail(w, http.StatusServiceUnavailable, "No database: "+err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), numberTimeout)
	defer cancel()
	out := make([]int64, len(req.Incidents))
	for i, in := range req.Incidents {
		if in.Entity == "" || in.Fired <= 0 {
			continue
		}
		if out[i], err = d.IncidentNumber(ctx, req.Model, in.Entity, time.UnixMilli(in.Fired)); err != nil {
			out[i] = 0
		}
	}
	reply.SendJSON(w, http.StatusOK, out)
}
