package maintenance

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	hmmaint "github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
	"github.com/azxmod/grafana-health-models/pkg/platform/routes"
)

// The maintenance resource behind the app's Maintenance page (src/pages/Maintenance), and for pipelines (a service
// account token with the Editor role): JSON in and out, docs/notifications/maintenance.md.
//
//	GET    /maintenance                 the windows (model_id, from, to narrow them): {"windows": [...]}
//	POST   /maintenance                 schedules one
//	POST   /maintenance/{id}/end        ends an active one now
//	PUT    /maintenance/{id}            edits one that hasn't ended (rev: the revision read; a stale one is 409 with the current window; a running one keeps its start)
//	DELETE /maintenance/{id}            removes one (an active one ends)
//
// Only Grafana Editors and Admins, and the members of the Grafana teams that own every model and entity the window
// covers (Options.May), like Mute; the datasource's service account may read the list (it shows the badge and the band).
// The user's login is the window's "By".

const (
	// maxWindow is the longest window; maxWindows how many are kept
	maxWindow  = records.MaxWindow
	maxWindows = 500
)

// windowView is a window as the resource answers: its status now, and, after a change, what went wrong without
// undoing it (the annotation not written).
type windowView struct {
	hmmaint.Window
	Status string `json:"status"`
	// Rev is the revision an edit names; LastChange the last change a person made
	Rev        int64         `json:"rev"`
	LastChange *windowChange `json:"lastChange,omitempty"`
	Warning    string        `json:"warning,omitempty"`
}

// windowChange is who changed a window last.
type windowChange struct {
	By   string    `json:"by"`
	At   time.Time `json:"at"`
	What string    `json:"what"`
}

func viewOf(w records.Window, now time.Time) windowView {
	v := windowView{Window: w.Window, Status: w.Status(now), Rev: w.Rev}
	if w.LastBy != "" {
		v.LastChange = &windowChange{By: w.LastBy, At: w.LastAt, What: w.LastWhat}
	}
	return v
}

// HandleMaintenance serves the list and schedules a window.
func (s *Windows) HandleMaintenance(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	if r.Method == http.MethodGet {
		reply.SendJSON(w, http.StatusOK, map[string]any{"windows": s.listWindows(r, now)})
		return
	}
	var req windowRequest
	if !reply.Decode(w, r, 1<<16, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	s.answer(w, func() (windowView, *reply.Refusal) {
		return s.Create(ctx, backend.UserFromContext(r.Context()), req, now)
	})
}

// HandleMaintenanceWindow ends (POST …/end), edits (PUT) or removes (DELETE) the window.
func (s *Windows) HandleMaintenanceWindow(w http.ResponseWriter, r *http.Request) {
	u := backend.UserFromContext(r.Context())
	win, ok := s.n.Records().Window(r.PathValue("id"))
	if !ok {
		reply.Fail(w, http.StatusNotFound, noSuchWindow)
		return
	}
	// An edit checks its own right (allowedEdit: the targets it changes); end and delete need the right for every target
	if r.Method != http.MethodPut && !s.allowedWindow(r.Context(), u, win.Targets) {
		reply.Fail(w, http.StatusForbidden, noRight)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	now := time.Now()
	switch r.Method {
	case http.MethodPut:
		var req windowRequest
		if !reply.Decode(w, r, 1<<16, &req) {
			return
		}
		s.answer(w, func() (windowView, *reply.Refusal) { return s.Edit(ctx, u, win, req, now) })
	case http.MethodDelete:
		s.answer(w, func() (windowView, *reply.Refusal) { return s.Delete(ctx, u, win, now) })
	default:
		s.answer(w, func() (windowView, *reply.Refusal) { return s.End(ctx, u, win, now) })
	}
}

// answer runs an operation and sends its view, or its refusal.
func (s *Windows) answer(w http.ResponseWriter, op func() (windowView, *reply.Refusal)) {
	v, bad := op()
	if bad != nil {
		bad.Send(w)
		return
	}
	reply.SendJSON(w, http.StatusOK, v)
}

// listWindows are the stored windows (newest start first), narrowed by model_id and the time range from/to
// (RFC 3339) when the request has them.
func (s *Windows) listWindows(r *http.Request, now time.Time) []windowView {
	q := r.URL.Query()
	from, _ := time.Parse(time.RFC3339Nano, q.Get("from"))
	to, _ := time.Parse(time.RFC3339Nano, q.Get("to"))
	all := s.n.Records().AllWindows()
	out := []windowView{}
	for _, w := range all {
		if w.Deleted {
			continue
		}
		if id := q.Get("model_id"); id != "" && !hasModel(w, id) {
			continue
		}
		if !from.IsZero() && w.End.Before(from) || !to.IsZero() && w.Start.After(to) {
			continue
		}
		out = append(out, viewOf(w, now))
	}
	slices.SortFunc(out, func(a, b windowView) int { return cmp.Or(b.Start.Compare(a.Start), strings.Compare(a.ID, b.ID)) })
	return out
}

// Routes mounts the maintenance windows' resources.
func (w *Windows) Routes(mux *http.ServeMux, wrap routes.Wrap) {
	mux.HandleFunc("GET /maintenance", wrap.Reads(w.HandleMaintenance))
	mux.HandleFunc("POST /maintenance", wrap.Writes(w.HandleMaintenance))
	mux.HandleFunc("POST /maintenance/{id}/end", wrap.Writes(w.HandleMaintenanceWindow))
	mux.HandleFunc("DELETE /maintenance/{id}", wrap.Writes(w.HandleMaintenanceWindow))
	mux.HandleFunc("PUT /maintenance/{id}", wrap.Writes(w.HandleMaintenanceWindow))
}
