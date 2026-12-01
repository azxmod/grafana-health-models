package settingsapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/namesread"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
	"github.com/azxmod/grafana-health-models/pkg/platform/routes"
)

// API serves the settings API; pkg/app fills it and calls Routes.
type API struct {
	Ops *operations.Store
	// Names reads the models, the teams and the entities the names are resolved against
	Names namesread.Reader
	// ContactPoints are the names of Grafana's contact points (nil: not checked)
	ContactPoints func(ctx context.Context) ([]string, error)
	// ValidChannel is the Teams channel ID of a channel override
	ValidChannel func(channel string) (string, error)
	// StateKeyErr is why the state encryption key can't seal a Workflow link (nil: it can, or there is none)
	StateKeyErr func() error
	// DropDelivery forgets a team's last delivery result of a destination that changed
	DropDelivery func(team, kind string)
	// SaveFailed answers a save of the operations that failed
	SaveFailed func(w http.ResponseWriter, err error)
	// Kick wakes the sync loop after a change
	Kick func()
	// ForgetTeams drops the app's cached read of Grafana's teams when it lacks the team (a team made a moment ago): this API
	// reads them fresh, and the pruning of the teams Grafana no longer has must not take the team for gone (nil: none)
	ForgetTeams func(ctx context.Context, team string)
	// Now is the time of a change (nil: now)
	Now func() time.Time
}

// Routes mounts the resources: w.Reads wraps the GETs, w.Writes the PUTs and DELETEs.
func (a *API) Routes(mux *http.ServeMux, w routes.Wrap) {
	reads, writes := w.Reads, w.Writes
	mux.HandleFunc("GET /settings/teams", reads(a.admin(a.listTeams)))
	mux.HandleFunc("GET /settings/teams/{name}", reads(a.admin(a.getTeam)))
	mux.HandleFunc("PUT /settings/teams/{name}", writes(a.admin(a.putTeam)))
	mux.HandleFunc("DELETE /settings/teams/{name}", writes(a.admin(a.deleteTeam)))
	mux.HandleFunc("GET /settings/models", reads(a.admin(a.listModels)))
	mux.HandleFunc("GET /settings/models/{name}", reads(a.admin(a.getModel)))
	mux.HandleFunc("PUT /settings/models/{name}", writes(a.admin(a.putModel)))
	mux.HandleFunc("DELETE /settings/models/{name}", writes(a.admin(a.deleteModel)))
}

// admin lets Grafana Admins through (the organization role, a service account's included) and refuses everyone else.
func (a *API) admin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !access.IsAdmin(backend.UserFromContext(r.Context())) {
			reply.Fail(w, http.StatusForbidden, "The settings API is for Grafana Admins: call it with a service account token whose role is Admin.")
			return
		}
		h(w, r)
	}
}

func (a *API) kick() {
	if a.Kick != nil {
		a.Kick()
	}
}

// forgetTeams lets the app's cached read of Grafana's teams see teams made a moment ago (ForgetTeams).
func (a *API) forgetTeams(r *http.Request, ids ...string) {
	if a.ForgetTeams == nil {
		return
	}
	for _, id := range ids {
		a.ForgetTeams(r.Context(), id)
	}
}

func (a *API) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

func (a *API) who(r *http.Request) audit.Auditor {
	au := audit.Of(backend.UserFromContext(r.Context()))
	au.Now = a.now()
	return au
}

// notesProblem is what the resolver's notes about the one declaration of a request mean: a model that no source lists
// is 404 (503 while a source didn't answer), anything else the request names wrongly is 400 with each note.
func notesProblem(notes []settingsfile.Note, partial bool) *reply.Refusal {
	if len(notes) == 0 {
		return nil
	}
	waiting, unread := true, true
	var msgs []string
	for _, n := range notes {
		waiting, unread = waiting && n.Waiting, unread && n.Unread
		if n.Waiting && !partial && n.Model != "" {
			msgs = append(msgs, "No source lists a model named "+n.Model+" yet; apply again once it exists.")
			continue
		}
		msgs = append(msgs, n.What)
	}
	p := reply.Refuse(http.StatusBadRequest, strings.Join(msgs, ". "))
	switch {
	case waiting && partial:
		p.Status = http.StatusServiceUnavailable
	case waiting:
		p.Status = http.StatusNotFound
	case unread:
		p.Status = http.StatusBadGateway
	}
	return p
}

// body is a request body read: the object, and the names of the keys it sets (a key named is declared, even when its
// value is empty: that clears the setting).
type body struct {
	keys map[string]bool
	// raw is each key's value as the body gave it, compact
	raw map[string]json.RawMessage
}

// decode reads the JSON body into v, refusing a key v lacks, and notes the keys the body names.
func decode(r *http.Request, v any) (body, error) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return body{}, err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		raw = []byte("{}")
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		return body{}, errors.New("Invalid JSON: " + err.Error())
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return body{}, errors.New("Invalid JSON: " + err.Error())
	}
	b := body{keys: map[string]bool{}, raw: map[string]json.RawMessage{}}
	for k, v := range keys {
		b.keys[k] = true
		var c bytes.Buffer
		if json.Compact(&c, v) == nil {
			b.raw[k] = c.Bytes()
		}
	}
	return b, nil
}

// lockFlag is whether the request asks to lock what it sets: ?lock=true.
func lockFlag(r *http.Request) bool {
	switch strings.ToLower(r.URL.Query().Get("lock")) {
	case "true", "1", "yes":
		return true
	}
	return false
}

// narrow is the narrowing of a model by the request's query: tenant, subscription, resourceGroup, source.
func narrow(r *http.Request) settingsfile.Narrow {
	q := r.URL.Query()
	return settingsfile.Narrow{Tenant: q.Get("tenant"), Subscription: q.Get("subscription"), ResourceGroup: q.Get("resourceGroup"), Source: q.Get("source")}
}

// teamID is the ID of the Grafana team of that name (case ignored).
func teamID(in settingsfile.Inputs, name string) (string, bool) {
	for _, t := range in.Teams {
		if strings.EqualFold(strings.TrimSpace(name), t.Name) {
			return t.ID, true
		}
	}
	return "", false
}

func teamName(in settingsfile.Inputs, id string) string {
	for _, t := range in.Teams {
		if t.ID == id {
			return t.Name
		}
	}
	return id
}

// read reads the names the request is resolved against, or answers 502.
func (a *API) read(w http.ResponseWriter, r *http.Request) (settingsfile.Inputs, bool) {
	in, err := a.Names.Inputs(r.Context(), nil)
	if err != nil {
		reply.Fail(w, http.StatusBadGateway, "Can't read Grafana's models and teams: "+err.Error())
		return in, false
	}
	return in, true
}
