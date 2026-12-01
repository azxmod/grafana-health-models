package teamsettings

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
	"github.com/azxmod/grafana-health-models/pkg/platform/routes"
)

// Access is what the handlers ask of the rules about who may do what and of Grafana's teams (pkg/platform/access;
// *access.Access is one).
type Access interface {
	// Read and Forget: Grafana's teams and their members, as read, and the cache dropped (Read is also audit.Teams)
	Read(ctx context.Context) ([]grafana.Team, map[int64][]grafana.TeamMember, error)
	Forget()
	RolesOf(ctx context.Context, login string) (map[string]access.Role, error)
	MayEditTeam(ctx context.Context, u *backend.User, team string) (bool, error)
	MayMute(ctx context.Context, u *backend.User, team string) (bool, error)
	InAnyTeam(ctx context.Context, login string, teams []string) (bool, error)
}

// API serves the teams' resources and forgets the teams Grafana no longer has. pkg/app fills it and mounts the
// handlers.
type API struct {
	Ops    *operations.Store
	Access Access
	// Names are the teams' names for the audit texts and the models' owners
	Names    *audit.Names
	Notifier *notify.Notifier
	// Grafana is the app's service account (nil: none); it reads the contact points
	Grafana *grafana.Client
	// HasBot, HasEmail and HasSlack say whether the Teams bot, the email channel and the Slack app are set up (the
	// channels as the instance runs them; read at each call)
	HasBot, HasEmail, HasSlack func() bool
	// StateKeyErr is why the state encryption key can't seal a Workflow link (nil: it can, or there is none)
	StateKeyErr func() error
	// SaveFailed answers a save of the operations that failed
	SaveFailed func(w http.ResponseWriter, err error)
	// Kick wakes the sync loop after a change
	Kick func()

	// Lists reads the models of every datasource (the test card shows one); nil: none
	Lists dsroute.Lister

	members memberCache
}

// The teams' resources behind the Owners and owner pages (src/pages/Teams): GET teams (every Grafana team, set up or
// not, and the user's place in each), GET teams/{id} (one team: its settings without the Workflow link, the models it
// owns and is subscribed to, its mutes, what the user may do) and PUT teams/{id} (its settings: the team's admins and
// org Admins).
// GET access/acknowledge is the datasource's question whether a user may acknowledge a model's alerts.

// HandleList is GET teams.
func (a *API) HandleList(w http.ResponseWriter, r *http.Request) {
	teams, members, err := a.Access.Read(r.Context())
	if err != nil {
		reply.Fail(w, http.StatusBadGateway, "Can't read Grafana's teams: "+err.Error())
		return
	}
	roles, _ := a.Access.RolesOf(r.Context(), access.LoginOf(backend.UserFromContext(r.Context())))
	ops := a.Ops.Get()
	rows := []Row{}
	var missing func(string) bool // Grafana's contact points, read once and only if a team has one
	deliveries := a.Notifier.Records().AllDeliveries()
	for _, t := range teams {
		id := strconv.FormatInt(t.ID, 10)
		row := Row{ID: id, Name: t.Name, Member: roles[id].Member, Admin: roles[id].Admin,
			HasAdmin: slices.ContainsFunc(members[t.ID], func(m grafana.TeamMember) bool { return m.Admin }), Admins: []string{}, MemberCount: len(members[t.ID])}
		var logins []string
		for _, m := range members[t.ID] {
			if m.Admin {
				logins = append(logins, m.Login)
			}
		}
		row.Admins, row.AdminCount = adminsShown(logins, roles[id].Member, access.IsAdmin(backend.UserFromContext(r.Context())))
		if s, ok := ops.Teams[id]; ok {
			// The members were read for the list: no read of each team's
			shown := s.Shown(ops.Key(), id, func() bool { return a.emailOn() && reachable(members[t.ID]) })
			if s.ContactPoint != "" {
				if missing == nil {
					missing = a.ContactPointMissing(r.Context())
				}
				shown.ContactPointMissing = missing(s.ContactPoint)
			}
			row.Settings = &shown
		}
		row.Deliveries = currentDeliveries(deliveries[id], row.Settings)
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(x, y Row) int { return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)) })
	reply.SendJSON(w, http.StatusOK, rows)
}

func (a *API) teamOf(w http.ResponseWriter, r *http.Request) (id, name string, ok bool) {
	id = r.PathValue("id")
	for i := 0; i < 2; i++ {
		if i == 1 {
			a.Access.Forget() // a team created since it was read
		}
		teams, _, err := a.Access.Read(r.Context())
		if err != nil {
			reply.Fail(w, http.StatusBadGateway, "Can't read Grafana's teams: "+err.Error())
			return "", "", false
		}
		for _, t := range teams {
			if strconv.FormatInt(t.ID, 10) == id {
				return id, t.Name, true
			}
		}
	}
	reply.Fail(w, http.StatusNotFound, "Grafana has no team "+id+".")
	return "", "", false
}

// HandleGet is GET teams/{id}.
func (a *API) HandleGet(w http.ResponseWriter, r *http.Request) {
	id, name, ok := a.teamOf(w, r)
	if !ok {
		return
	}
	reply.SendJSON(w, http.StatusOK, a.view(r.Context(), backend.UserFromContext(r.Context()), id, name))
}

// HandleTest is POST teams/{id}/test: a test card through the team's bot channel and Workflow link (with ?kind=email,
// a test email to its addresses; with ?kind=slack a test card in its Slack channel), for the
// team's admins and org Admins (who set them). It answers the team with the new results.
func (a *API) HandleTest(w http.ResponseWriter, r *http.Request) {
	id, name, ok := a.teamOf(w, r)
	if !ok {
		return
	}
	u := backend.UserFromContext(r.Context())
	if may, err := a.Access.MayEditTeam(r.Context(), u, id); !may {
		msg := "Only the team's admins and org Admins can send a test card."
		if err != nil {
			msg = "Can't read the team's admins: " + err.Error()
		}
		reply.Fail(w, http.StatusForbidden, msg)
		return
	}
	var kinds []string
	s := a.Ops.Get().Teams[id]
	switch {
	case r.URL.Query().Get("kind") == card.KindEmail:
		if len(s.Email) == 0 && !s.MembersEmailed() {
			reply.Fail(w, http.StatusBadRequest, "The team has no email address: save one first, or turn Email the members on.")
			return
		}
		if members, _ := a.MemberEmails(r.Context(), id); len(s.Email) == 0 && len(members) == 0 {
			reply.Fail(w, http.StatusBadRequest, "The team has no email address, and none of its members has one in Grafana.")
			return
		}
		if !a.HasEmail() {
			reply.Fail(w, http.StatusBadRequest, "The plugin has no SMTP settings: set them on its Configuration page.")
			return
		}
		kinds = []string{card.KindEmail}
	case r.URL.Query().Get("kind") == card.KindSlack:
		if s.Slack == "" {
			reply.Fail(w, http.StatusBadRequest, "The team has no Slack channel: save one first.")
			return
		}
		if !a.HasSlack() {
			reply.Fail(w, http.StatusBadRequest, "The plugin has no Slack bot token: set it on its Configuration page.")
			return
		}
		kinds = []string{card.KindSlack}
	case s.Channel == "" && s.Workflow == "":
		reply.Fail(w, http.StatusBadRequest, "The team has no Teams channel and no Workflow link: save one first.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	a.Notifier.TestCard(ctx, id, a.testModel(ctx, id), kinds...)
	reply.SendJSON(w, http.StatusOK, a.view(r.Context(), u, id, name))
}

// HandleAckAccess is GET access/acknowledge?login=&model= for the datasource's acknowledge resource (as its managed
// service account): whether the user is a member of the team that owns the model or of one subscribed (Assigned) to any of its
// entities.
func (a *API) HandleAckAccess(w http.ResponseWriter, r *http.Request) {
	if !access.DatasourceAccount(backend.UserFromContext(r.Context()), backend.PluginConfigFromContext(r.Context()).OrgID) {
		reply.Fail(w, http.StatusForbidden, "Only the datasource asks this.")
		return
	}
	q := r.URL.Query()
	m := a.Ops.Get().ModelOf(q.Get("model"))
	teams := m.ActTeams()
	if m.Owner != "" {
		teams = append(teams, m.Owner)
	}
	allowed, err := a.Access.InAnyTeam(r.Context(), q.Get("login"), teams)
	if err != nil {
		reply.Fail(w, http.StatusBadGateway, err.Error())
		return
	}
	reply.SendJSON(w, http.StatusOK, map[string]bool{"allowed": allowed})
}

// Routes mounts the teams' resources.
func (a *API) Routes(mux *http.ServeMux, w routes.Wrap) {
	mux.HandleFunc("GET /contact-points", w.Reads(a.HandleContactPoints))
	mux.HandleFunc("GET /teams", a.HandleList)
	mux.HandleFunc("GET /teams/{id}", w.Reads(a.HandleGet))
	mux.HandleFunc("PUT /teams/{id}", w.Writes(a.HandlePut))
	mux.HandleFunc("PUT /teams/{id}/follow", w.Writes(a.HandlePutFollow))
	mux.HandleFunc("POST /teams/{id}/test", w.Writes(a.HandleTest))
	mux.HandleFunc("GET /access/acknowledge", a.HandleAckAccess)
}
