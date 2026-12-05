package diagnostics

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
	"github.com/azxmod/grafana-health-models/pkg/platform/routes"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/evaluator"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/dbsetup"
	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
	"github.com/azxmod/grafana-health-models/pkg/platform/settings"
)

// Diagnostics (docs/contributing/design/diagnostics.md): what AzX Health Models sees is wrong or odd, as lines of facts (what was
// seen, since when, how often), computed from what it already has: its settings and connections, the state's records,
// the plugin's database and the models' status. Nothing is stored; the lines of a read are kept for diagTTL, because
// the page and every open model page ask. This file is the resource and its cache; the lines are in
// plugin.go (Plugin) and models.go (Models).

// State is what the Plugin lines ask of the state (*state.Store is one).
type State interface {
	// Lost is why this instance lost the state ("": it holds it)
	Lost() string
	// Holding says whether this instance holds the state
	Holding() bool
	// ReadError is why the state can't be used ("": it can): no database, one still opening, a failed read
	ReadError() string
}

// Deps is what the resources read; pkg/app fills it. Everything but Ops, State and TeamName may be nil or zero.
type Deps struct {
	State State
	Ops   *operations.Store
	// Database is the plugin's own database (nil: none)
	Database *dbsetup.Database
	// Router has the datasources that make the union of the model lists partial (nil: none)
	Router *dsroute.Router
	// Failing are the models whose history copy fails (nil without a recorder)
	Failing func() map[string]db.RecorderFailure
	// Deliveries are the last results of every team's destinations (nil without a notifier)
	Deliveries func() map[string]map[string]records.Delivery
	// OpenCards are the cards not yet resolved, by key (nil without a notifier)
	OpenCards func() map[string]records.Card
	// NestingProblems are the custom entities whose nested model of another source can't be read (nil: none are
	// evaluated)
	NestingProblems func(ctx context.Context) []evaluator.NestingProblem
	// Frames runs one of the datasource's model queries as the app's service account (nil: none)
	Frames func(ctx context.Context, queryType string) ([]frames.Frame, error)
	// SettingsNotes are what the settings file's declarations say is wrong or waiting (nil: no settings file)
	SettingsNotes func(ctx context.Context) []settingsfile.Note
	// DirectoryCheck signs in to Microsoft Graph and reads one page of groups: the Directory setting's check (nil: the
	// directory isn't set up)
	DirectoryCheck func(ctx context.Context) error
	// TeamName is a team's name in Grafana
	TeamName func(ctx context.Context, id string) string
	// TeamGone says Grafana no longer has the team (deleted there, its settings not yet pruned); nil: no team is gone
	TeamGone func(ctx context.Context, id string) bool
	// Conn, Rendering and Posters are the connections as this instance runs them
	Conn      settings.Connections
	Rendering bool
	Posters   map[string]card.Poster
	// Retention (the history's) and FlapChanges (0: the default) are settings the lines read
	Retention   time.Duration
	FlapChanges int
}

// API serves GET diagnostics, GET connections and GET rendering/stats.
type API struct {
	Deps
	// diag keeps the lines for a few seconds; the bot's last sign-in check is shared by the Configuration page and
	// Diagnostics (botSignIn)
	diag    diagCache
	botMu   sync.Mutex
	botSeen *botCheck
	botAt   time.Time
}

// New is the API for these dependencies.
func New(d Deps) *API { return &API{Deps: d} }

// Diagnostic areas.
const (
	areaPlugin   = "plugin"
	areaModels   = "models"
	areaEntities = "entities"
)

// Severities.
const (
	sevCritical = "critical"
	sevError    = "error"
	sevWarning  = "warning"
	sevInfo     = "info"
)

const (
	flapWindow = time.Hour
	// stuckUnknown is how long an entity or signal stays Unknown before it is a line
	stuckUnknown = 30 * time.Minute
	// freshEntity is how recently the record must have seen an entity for its state to count
	freshEntity = 10 * time.Minute
	// diagTTL is how long the lines (and the models' status they come from) are kept
	diagTTL = 30 * time.Second
	// botCheckAge is how old the Teams bot's last sign-in check may be for Diagnostics to reuse it
	botCheckAge = 5 * time.Minute
)

// diagLink says where a line's action goes; the frontend makes the address.
type diagLink struct {
	// Kind is "model" (the model page), "model-settings" (its Settings tab), "team" (the team's drawer), "settings" (a tab of the plugin's configuration page, named by ID: teams, email, images, database, advanced)
	Kind  string `json:"kind"`
	ID    string `json:"id,omitempty"`
	Label string `json:"label"`
}

// diagLine is one thing seen.
type diagLine struct {
	ID       string `json:"id"`
	Area     string `json:"area"`
	Severity string `json:"severity"`
	// What is the fact, in words. A time in it is the token {at:time} or {at:datetime}, for the page to write in the
	// viewer's time zone from At (the server knows no zone of the viewer's)
	What string    `json:"what"`
	At   time.Time `json:"at,omitzero"`
	// Where is a place that is not a model or an entity: the settings file's line ("settings.yaml:21")
	Where string `json:"where,omitempty"`
	// Model, ModelName and Entity say where
	Model     string    `json:"model,omitempty"`
	ModelName string    `json:"modelName,omitempty"`
	Entity    string    `json:"entity,omitempty"`
	Since     time.Time `json:"since,omitzero"`
	// Count is how often, where that is the fact (state changes in the window)
	Count int       `json:"count,omitempty"`
	Link  *diagLink `json:"link,omitempty"`
}

type diagReply struct {
	Lines []diagLine `json:"lines"`
	// Restricted: Viewers get the Models lines only, without the errors' text
	Restricted bool `json:"restricted,omitempty"`
	// FlapChanges is the threshold for flapping
	FlapChanges int `json:"flapChanges"`
	// Problems are what couldn't be read (a source that doesn't answer); the lines are then incomplete
	Problems []string `json:"problems"`
}

// flapThreshold is how many state changes in the window make an entity flapping.
func (a *API) flapThreshold() int {
	if a.FlapChanges > 0 {
		return a.FlapChanges
	}
	return settings.DefaultFlapChanges
}

// statusRow is a model as the models' status (or, for one model, the model list) names it: a row without an ID is a
// custom model file that doesn't validate (Type "custom") or a source that can't list its models (no Type), Error says why.
type statusRow struct{ id, name, typ, err string }

// diagCache keeps the replies by viewer class and model, and the models' status, for diagTTL; one read at a time, so
// a page and its drawers asking together make one read of everything. ttl < 0 keeps nothing (tests).
type diagCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	replies map[string]cachedDiag
	status  cachedStatus
	// unsettled: the read in hand is of a starting plugin (settling), so it is kept for no one
	unsettled bool
}

type cachedDiag struct {
	at  time.Time
	rep diagReply
}

type cachedStatus struct {
	at   time.Time
	rows []statusRow
	err  error
}

func (c *diagCache) life() time.Duration { return cmp.Or(c.ttl, diagTTL) }

// HandleDiagnostics answers GET /diagnostics[?model=<id>] for everyone who can use the plugin, like the Settings page.
// Editors and Admins get all three areas with the errors' text; the others the Models lines only, and what is
// wrong with a model without its error text. With model, only that model's lines (the model page's box).
func (a *API) HandleDiagnostics(w http.ResponseWriter, r *http.Request) {
	full := access.CanChange(backend.UserFromContext(r.Context()))
	only := r.URL.Query().Get("model")
	key := strconv.FormatBool(full) + "|" + strings.ToLower(only)
	c := &a.diag
	c.mu.Lock()
	defer c.mu.Unlock()
	if hit, ok := c.replies[key]; ok && c.ttl >= 0 && time.Since(hit.at) < c.life() {
		reply.SendJSON(w, http.StatusOK, hit.rep)
		return
	}
	c.unsettled = a.settling()
	rep := a.diagnose(r.Context(), only, full)
	if c.ttl >= 0 && !c.unsettled {
		if c.replies == nil {
			c.replies = map[string]cachedDiag{}
		}
		c.replies[key] = cachedDiag{at: time.Now(), rep: rep}
	}
	reply.SendJSON(w, http.StatusOK, rep)
}

// diagnose makes the lines of one read (the caller holds the cache's lock).
func (a *API) diagnose(ctx context.Context, only string, full bool) diagReply {
	rep := diagReply{Lines: []diagLine{}, Problems: []string{}, FlapChanges: a.flapThreshold(), Restricted: !full}
	rows, statusErr := a.statusRows(ctx, only)
	if only == "" && full {
		rep.Lines = append(rep.Lines, a.pluginLines(ctx, rows)...)
		rep.Lines = append(rep.Lines, a.integrationLines(ctx)...)
		rep.Lines = append(rep.Lines, a.unmatchedLines(ctx)...)
	}
	ml, problems := a.modelLines(ctx, diagRun{only: only, full: full, rows: rows, statusErr: statusErr})
	rep.Lines, rep.Problems = append(rep.Lines, ml...), append(rep.Problems, problems...)
	rep.Lines = withoutSignInEchoes(rep.Lines)
	rank := map[string]int{sevCritical: -1, sevError: 0, sevWarning: 1, sevInfo: 2}
	slices.SortStableFunc(rep.Lines, func(x, y diagLine) int { return cmp.Compare(rank[x.Severity], rank[y.Severity]) })
	return rep
}

// statusRows are the models as named by the models' status, which is read for every model and kept for diagTTL. For
// one model (only) a status still kept is used; otherwise the cheap model list gives the names, without errors.
func (a *API) statusRows(ctx context.Context, only string) ([]statusRow, error) {
	c := &a.diag
	if c.ttl >= 0 && !c.status.at.IsZero() && time.Since(c.status.at) < c.life() {
		return c.status.rows, c.status.err
	}
	if only != "" {
		frames, err := a.statusFrames(ctx, "modelList")
		return listRows(frames), err
	}
	frames, err := a.statusFrames(ctx, "modelStatus")
	rows := statusRowsOf(frames)
	c.unsettled = c.unsettled || settlingRows(rows)
	if c.ttl >= 0 && !c.unsettled {
		c.status = cachedStatus{at: time.Now(), rows: rows, err: err}
	}
	return rows, err
}

// settling is whether the plugin is still starting: the state can't be read yet (the database is opening), so the lines
// and the status of a read made now (a Critical "No database", the models made through the API not read yet) are about
// to be wrong, and are not kept for diagTTL.
func (a *API) settling() bool {
	return a.State != nil && a.State.ReadError() != "" && !a.State.Holding()
}

// settlingRows is whether the models' status says the models made through the API are not read yet: the datasource reads
// them again within its rescan, so the status is not kept.
func settlingRows(rows []statusRow) bool {
	for _, r := range rows {
		if strings.Contains(r.err, "are not read yet") {
			return true
		}
	}
	return false
}

// statusFrames runs one of the datasource's model queries (Deps.Frames).
func (a *API) statusFrames(ctx context.Context, queryType string) ([]frames.Frame, error) {
	if a.Frames == nil {
		return nil, errors.New("AzX Health Models has no service account, so it can't read the models")
	}
	return a.Frames(ctx, queryType)
}

// statusRowsOf are the status rows of the frames, a model once: the frames come in the datasources' order, so the
// first row of a model is its owner's.
func statusRowsOf(frames []frames.Frame) []statusRow {
	var out []statusRow
	seen := map[string]bool{}
	for _, f := range frames {
		for i := range f.Cols["Model"] {
			r := statusRow{id: f.Str("id", i), name: f.Str("Model", i), typ: f.Str("Type", i), err: f.Str("Error", i)}
			if k := strings.ToLower(r.id); r.id == "" || !seen[k] {
				seen[k] = true
				out = append(out, r)
			}
		}
	}
	return out
}

// listRows are the model list's rows (text is the name, value the ID).
func listRows(frames []frames.Frame) []statusRow {
	var out []statusRow
	// policy: a partial list is shown as it is
	for _, r := range dsroute.ReadModelList(frames).Distinct() {
		out = append(out, statusRow{id: r.ID, name: r.Name, typ: r.Description})
	}
	return out
}

// modelNameOf is a model's name from the rows; its ID, which is opaque, when the models' status doesn't list it.
func modelNameOf(rows []statusRow, id string) string {
	for _, r := range rows {
		if r.id != "" && strings.EqualFold(r.id, id) {
			return r.name
		}
	}
	return id
}

// dbHandle is the plugin's database, or why there is none (no database, still opening, unreachable).
func (a *API) dbHandle() (*db.DB, error) { return a.Database.Handle() }

// Routes mounts the Diagnostics, Connections and rendering resources.
func (a *API) Routes(mux *http.ServeMux, w routes.Wrap) {
	mux.HandleFunc("GET /rendering/stats", a.HandleRenderStats)
	mux.HandleFunc("GET /connections", a.HandleConnections)
	mux.HandleFunc("GET /diagnostics", a.HandleDiagnostics)
	mux.HandleFunc("GET /cards", w.Reads(a.HandleOpenCards))
}
