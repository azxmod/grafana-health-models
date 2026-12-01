package models

import (
	"context"
	"net/http"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/changes"
	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// The models' settings and ownership (docs/contributing/design/model-ownership.md), in the operations by model ID in lower case:
// the alerts source (Azure Monitor health models) and the ownership: the owner, the
// subscriptions and Notifications (pkg/engine/ownership). A model without an entry has the defaults: Azure alerts,
// no owner, notifications on. The model page changes them through PUT model?id= (settings and
// subscriptions) and POST model/owner?id= (take, release, set), by the rules of pkg/platform/access.

// Access is what the handlers ask of the rules about who may do what (pkg/platform/access; *access.Access is one).
type Access interface {
	MayEditModel(ctx context.Context, u *backend.User, owner string) (bool, error)
	MayTake(ctx context.Context, u *backend.User, team string) (bool, error)
	InAnyTeam(ctx context.Context, login string, teams []string) (bool, error)
	// Read and Forget: Grafana's teams, as read and the cache dropped (Read is also audit.Teams)
	Read(ctx context.Context) ([]grafana.Team, map[int64][]grafana.TeamMember, error)
	Forget()
}

// API serves the models' resources and prunes the entries of gone models. pkg/app fills it and mounts the handlers.
type API struct {
	Ops    *operations.Store
	Access Access
	// Names are the teams' names for the audit texts
	Names *audit.Names
	// Lists reads the model lists of every datasource (nil: none)
	Lists dsroute.Lister
	// ValidChannel is the Teams channel ID of a channel override, "" for none, an error for anything else (the team
	// handlers' check; models must not import them)
	ValidChannel func(channel string) (string, error)
	// SaveFailed answers a save of the operations that failed
	SaveFailed func(w http.ResponseWriter, err error)
	// Kick wakes the sync loop after a change
	Kick func()
	// Forget drops what the records keep of a model that is gone (its mutes, held notifications, windows); key is its
	// operations key
	Forget func(key string)
	// Listed replaces the model list query in listed (the tests' list)
	Listed func(ctx context.Context, id string) (string, error)

	// pruned is when the sync loop last read the model list to prune model entries (the sync loop's only)
	pruned time.Time
}

// MayMaintain is whether u is a member of the team that owns the model (any entity, or the model itself, "") or of a
// team subscribed (Assigned) to the entity, so may schedule maintenance on it (features/maintenance; Editors and Admins may
// anyway).
func (a *API) MayMaintain(ctx context.Context, u *backend.User, modelID, entity string) bool {
	m := a.Ops.Get().ModelOf(modelID)
	teams := m.ActFor(entity)
	if m.Owner != "" {
		teams = append(teams, m.Owner)
	}
	ok, _ := a.Access.InAnyTeam(ctx, access.LoginOf(u), teams)
	return ok
}

// Reply is GET model?id=: the model's settings as they apply, its owner and subscriptions (Grafana team IDs),
// and what the user may do.
type Reply struct {
	ID string `json:"id"`
	// Rev is the revision of the model's document: a save sends it back
	Rev           int64                             `json:"rev"`
	Settings      modelSettingsShown                `json:"settings"`
	Owner         string                            `json:"owner,omitempty"`
	Subscriptions map[string]ownership.Subscription `json:"subscriptions"`
	// CanEdit: change the settings and subscriptions, release; CanSet: set or reset the owner (Admins)
	CanEdit bool `json:"canEdit"`
	CanSet  bool `json:"canSet"`
	// LastChange is who changed the model's settings or subscriptions last; OwnerChange who took, removed or set the owner
	LastChange  *ownership.Change `json:"lastChange,omitempty"`
	OwnerChange *ownership.Change `json:"ownerChange,omitempty"`
	// Provisioned are the settings the settings file sets (owner, notifications, alertsSource),
	// read-only on the page; ProvisionedTeams the teams whose subscription it sets
	Provisioned      []string `json:"provisioned,omitempty"`
	ProvisionedTeams []string `json:"provisionedTeams,omitempty"`
	// ProvisionedApi and ProvisionedTeamsApi are those the settings API locked (the rest is the file's)
	ProvisionedApi      []string `json:"provisionedApi,omitempty"`
	ProvisionedTeamsApi []string `json:"provisionedTeamsApi,omitempty"`
}

// modelSettingsShown are the settings PUT model?id= changes.
type modelSettingsShown struct {
	AlertsSource  string `json:"alertsSource,omitempty"`
	Notifications *bool  `json:"notifications,omitempty"`
}

func (a *API) view(ctx context.Context, u *backend.User, id string) Reply {
	ops := a.Ops.Get()
	m := ops.ModelOf(id)
	rep := Reply{ID: id, Rev: ops.Rev(state.KindModel, ids.ModelKey(id)), Owner: m.Owner, Subscriptions: m.Subscriptions, LastChange: m.LastChange, OwnerChange: m.OwnerChange,
		Settings: modelSettingsShown{AlertsSource: m.AlertsSource, Notifications: m.Notifications}}
	rep.Provisioned, rep.ProvisionedApi = operations.LockedUnion(m.Managed, m.API)
	rep.ProvisionedTeams, rep.ProvisionedTeamsApi = operations.RowsUnion(m.ManagedRows, m.LockedRows())
	if rep.Subscriptions == nil {
		rep.Subscriptions = map[string]ownership.Subscription{}
	}
	rep.CanEdit, _ = a.Access.MayEditModel(ctx, u, m.Owner)
	rep.CanSet = access.IsAdmin(u)
	return rep
}

// HandleGet is GET model?id=<model ID>.
func (a *API) HandleGet(w http.ResponseWriter, r *http.Request) {
	reply.SendJSON(w, http.StatusOK, a.view(r.Context(), backend.UserFromContext(r.Context()), r.URL.Query().Get("id")))
}

// HandlePut is PUT model?id=<model ID>: the model's settings and its subscriptions, by the owner team's admins
// and org Admins.
func (a *API) HandlePut(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	u := backend.UserFromContext(r.Context())
	var in modelSave
	if !reply.Decode(w, r, 1<<18, &in) {
		return
	}
	// Read before the save takes the operations' lock
	env := changes.ModelEnv{CanReceive: a.Ops.Get().Destinations().CanReceive, ValidChannel: a.ValidChannel}
	au := audit.Of(u)
	var what string
	err := a.Ops.ChangeModel(id, func(m operations.Model, rev int64) (operations.Model, error) {
		// Checked against the owner as it is under the lock, so a change can't land on a model just given away
		if may, _ := a.Access.MayEditModel(r.Context(), u, m.Owner); !may {
			if m.Owner == "" {
				return m, reply.Forbidden("The model has no owner: a team's admins can take it first (Grafana Admins can change it).")
			}
			return m, reply.Forbidden("Only the owner team's admins and Grafana Admins can change the model.")
		}
		if operations.Stale(rev, in.Rev, func() bool { return in.settingsSame(m) && in.rowSame(m) }) {
			return m, operations.StaleError{Last: m.LastChange}
		}
		next, text, err := changes.ApplyModel(m, in.change(), env, au)
		what = text
		return next, err
	})
	if a.stale(w, r, id, err) {
		return
	}
	if err != nil {
		a.SaveFailed(w, err)
		return
	}
	audit.LogChange(au, "model", id, what)
	a.Kick()
	reply.SendJSON(w, http.StatusOK, a.view(r.Context(), u, id))
}
