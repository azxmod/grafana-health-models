package timeline

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// Timeline serves the alert timeline: what the notifier and the features wrote to the store, for an alert.
type Timeline struct {
	Store Store
	// N resolves a card's Mute key to its alert
	N *notify.Notifier
	// TeamName is a Grafana team's name by its ID; nil: the events' own (kept when they were written)
	TeamName func(ctx context.Context, id string) string
}

// Item is one event of the timeline, as the Alerts page's drawer shows it.
type Item struct {
	// At is the time of the event, in milliseconds
	At    int64  `json:"at"`
	Kind  string `json:"kind"`
	Actor string `json:"actor"`
	// Team is the Grafana team's ID (the page names it); Card the card's key
	Team     string         `json:"team,omitempty"`
	TeamName string         `json:"teamName,omitempty"`
	Card     string         `json:"card,omitempty"`
	Detail   map[string]any `json:"detail,omitempty"`
	// Image is the id of the tree's image at the event (GET timeline/image)
	Image string `json:"image,omitempty"`
}

// Facts are what the events say of the alert itself, for a drawer whose alert has no open card to read them from.
type Facts struct {
	ModelID    string `json:"modelId,omitempty"`
	Commitment string `json:"commitment,omitempty"`
	Model      string `json:"model,omitempty"`
	Severity   string `json:"severity,omitempty"`
	// Fired is when the alert fired, in milliseconds
	Fired int64 `json:"fired,omitempty"`
	// Incident is the incident's running number (0: none)
	Incident int64 `json:"incident,omitempty"`
	// ReadError: the alert is a "can't read" card, of no model (the drawer has no model to open)
	ReadError bool `json:"readError,omitempty"`
}

// Answer is the timeline resource's reply.
type Answer struct {
	Events []Item `json:"events"`
	Alert  Facts  `json:"alert"`
	// RecordedFrom is when the oldest event of any alert was recorded, in milliseconds (0: none yet): the timelines
	// are complete from there on
	RecordedFrom int64 `json:"recordedFrom"`
}

// HandleTimeline is GET timeline. The alert is named by one card's Mute key (?card=, an open or recent card) or by its
// model, entity and the time it fired (?model=&entity=&fired=, milliseconds: a past alert of the History view). Oldest
// event first. A card's link adds &fired= (its incident). Everyone who can read the Alerts page reads it; the error text of a
// failed delivery only Editors and Admins.
func (t *Timeline) HandleTimeline(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	model, entity := q.Get("model"), q.Get("entity")
	var fired time.Time
	if ms, err := strconv.ParseInt(q.Get("fired"), 10, 64); err == nil && ms > 0 {
		fired = time.UnixMilli(ms)
	}
	if key := q.Get("card"); key != "" {
		target, ok := t.N.Records().MuteTarget(key)
		if !ok {
			reply.Fail(w, http.StatusNotFound, "Grafana doesn't know this card (any more).")
			return
		}
		e, ok := t.N.EventOfGroup(target.Group, alertevents.Posted, time.Now())
		if !ok {
			reply.Fail(w, http.StatusNotFound, "This card is of no alert.")
			return
		}
		// The card's Timeline link names its incident (&fired=); without one it is the group's newest
		model, entity = e.Model, e.Entity
		if fired.IsZero() {
			fired = e.Fired
		}
	}
	if model == "" || entity == "" {
		reply.Fail(w, http.StatusBadRequest, "Name the alert: card, or model, entity and fired.")
		return
	}
	events, from, err := t.Store.read(r.Context(), model, entity, fired)
	if err != nil {
		reply.Fail(w, http.StatusServiceUnavailable, "No database: "+err.Error())
		return
	}
	out := Answer{Events: []Item{}}
	if !from.IsZero() {
		out.RecordedFrom = from.UnixMilli()
	}
	// The channel's error text is for those who may see the integrations (Diagnostics): Editors and Admins
	may := access.CanChange(backend.UserFromContext(r.Context()))
	for _, e := range events {
		it := Item{At: e.At.UnixMilli(), Kind: e.Kind, Actor: e.Actor, Team: e.Team, Card: e.Card, Image: e.ImageID}
		if e.Detail != "" && e.Detail != "{}" {
			_ = json.Unmarshal([]byte(e.Detail), &it.Detail)
		}
		if e.Kind == string(alertevents.DeliveryFailed) && !may {
			delete(it.Detail, "error")
		}
		if e.Team != "" {
			it.TeamName, _ = it.Detail["teamName"].(string)
			if t.TeamName != nil {
				if name := t.TeamName(r.Context(), e.Team); name != "" && name != "team "+e.Team {
					it.TeamName = name
				}
			}
		}
		out.Alert.ModelID = e.Model
		out.Alert.ReadError = e.Model == card.ReadErrorModel
		if c, ok := it.Detail["commitment"].(string); ok && out.Alert.Commitment == "" {
			out.Alert.Commitment = c
			out.Alert.Model, _ = it.Detail["model"].(string)
		}
		if sv, ok := it.Detail["severity"].(string); ok && out.Alert.Severity == "" {
			out.Alert.Severity = sv
		}
		if !e.Fired.IsZero() {
			out.Alert.Fired = e.Fired.UnixMilli()
		}
		out.Events = append(out.Events, it)
	}
	// An incident no card was posted for has no events: it is the one the request names
	if out.Alert.Fired == 0 && !fired.IsZero() {
		out.Alert.Fired, out.Alert.ModelID = fired.UnixMilli(), model
	}
	if out.Alert.Fired != 0 {
		if d, err := t.Store.H(); err == nil {
			out.Alert.Incident, _ = d.IncidentNumberOf(r.Context(), out.Alert.ModelID, entity, time.UnixMilli(out.Alert.Fired))
		}
	}
	reply.SendJSON(w, http.StatusOK, out)
}

// HandleImage is GET timeline/image?id=<hash>: the PNG of a tree as drawn. Its content never changes under its id,
// so it is cached for good. The same readers as the timeline.
func (t *Timeline) HandleImage(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if len(id) != 64 || strings.Trim(id, "0123456789abcdef") != "" {
		http.Error(w, "no such image", http.StatusBadRequest)
		return
	}
	data, ok, err := t.Store.Image(r.Context(), id)
	switch {
	case err != nil:
		http.Error(w, "No database: "+err.Error(), http.StatusServiceUnavailable)
	case !ok:
		http.Error(w, "The image is gone (it was forgotten with the records).", http.StatusNotFound)
	default:
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		w.Header().Set("ETag", `"`+id+`"`)
		_, _ = w.Write(data)
	}
}

// HandleAcknowledged is POST timeline/acknowledged (a form: alert, the Azure alert's ID): the Acknowledge page tells the
// app that the user acknowledged it, and the timeline of the open alert with that Azure alert says who did, with the
// user's login, before the card shows Azure's state. Editors and Admins, as Acknowledge itself; 204 whether or not an
// open alert has that ID (an alert with no card has no timeline to write).
func (t *Timeline) HandleAcknowledged(w http.ResponseWriter, r *http.Request) {
	u := backend.UserFromContext(r.Context())
	switch {
	case r.Method != http.MethodPost:
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	case !reply.FromFrontend(r.Header):
		reply.Fail(w, http.StatusForbidden, "Post this from Grafana's pages.")
		return
	case !access.CanChange(u):
		reply.Fail(w, http.StatusForbidden, "Acknowledging needs an Editor or an Admin.")
		return
	}
	if err := r.ParseForm(); err != nil {
		reply.Fail(w, http.StatusBadRequest, "Invalid form: "+err.Error())
		return
	}
	id := r.PostForm.Get("alert")
	for _, a := range t.N.Records().OpenAlerts() {
		if id != "" && a.AzureAlertID == id && len(a.Teams) > 0 {
			t.N.EmitGroup(a.Teams[0].Group, alertevents.Acknowledged, "acknowledged", cmp.Or(access.NameOf(u), "someone"), map[string]any{})
			break
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
