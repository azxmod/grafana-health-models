package models

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/changes"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

// ownerAction is POST model/owner?id=: take (an unowned model for a team whose admin the user is), release (Remove on the page: the
// owner's admins, Admins: the model is unowned and silent) or set (Admins: a team, whoever owns it now; no team:
// reset).
type ownerAction struct {
	Action string `json:"action"`
	Team   string `json:"team"`
	// Rev is the revision of the model's document the page read and ExpectOwner the owner it showed ("" none)
	// (operations.Stale); without Rev nothing is checked
	Rev         *int64  `json:"rev"`
	ExpectOwner *string `json:"expectOwner"`
}

// HandleOwner is POST model/owner?id=<model ID>.
func (a *API) HandleOwner(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	u := backend.UserFromContext(r.Context())
	var in ownerAction
	if !reply.Decode(w, r, 1<<16, &in) {
		return
	}
	in.Team = strings.TrimSpace(in.Team)
	au := audit.Of(u)
	// Who may do what, and that the model and the team exist, is checked before the change; a release's access is
	// checked again under the operations' lock
	switch in.Action {
	case changes.OwnerTake:
		if may, err := a.Access.MayTake(r.Context(), u, in.Team); !may || in.Team == "" {
			reply.Fail(w, http.StatusForbidden, reply.OrRead(err, "Only a team's admins can take a model for the team."))
			return
		}
		listed, err := a.listed(r.Context(), id)
		if err != nil {
			status := http.StatusBadGateway
			if errors.Is(err, ErrUnlisted) {
				status = http.StatusNotFound
			}
			reply.Fail(w, status, "Can't take this model: "+err.Error()+".")
			return
		}
		id = listed // the entry and the audit text name it as the source does
		if !a.teamExists(r.Context(), in.Team) {
			reply.Fail(w, http.StatusNotFound, "Grafana has no team "+in.Team+".")
			return
		}
	case changes.OwnerRelease:
	case changes.OwnerSet:
		if !access.IsAdmin(u) {
			reply.Fail(w, http.StatusForbidden, "Only Grafana Admins can set or reset a model's owner.")
			return
		}
		if in.Team != "" && !a.teamExists(r.Context(), in.Team) {
			reply.Fail(w, http.StatusNotFound, "Grafana has no team "+in.Team+".")
			return
		}
	default:
		reply.Fail(w, http.StatusBadRequest, `The action is take, release or set.`)
		return
	}
	change := changes.OwnerChange{Action: in.Action, Team: in.Team}
	if in.Team != "" && in.Action != changes.OwnerRelease {
		change.TeamName = a.Names.Team(r.Context(), a.Access, in.Team)
	}
	var what string
	err := a.Ops.ChangeModel(id, func(m operations.Model, rev int64) (operations.Model, error) {
		// The owner the page read is the part this replaces
		if operations.Stale(rev, in.Rev, func() bool { return in.ExpectOwner != nil && *in.ExpectOwner == m.Owner }) {
			return m, operations.StaleError{Last: m.OwnerChange}
		}
		if in.Action == changes.OwnerRelease {
			if may, _ := a.Access.MayEditModel(r.Context(), u, m.Owner); !may || m.Owner == "" {
				return m, reply.Forbidden("Only the owner team's admins and Grafana Admins can release a model that has an owner.")
			}
		}
		next, text, err := changes.ApplyOwner(m, change, au)
		what = text
		return next, err
	})
	if a.stale(w, r, id, err) {
		return
	}
	if err != nil {
		if errors.Is(err, ownership.ErrOwned) {
			reply.Fail(w, http.StatusConflict, "The model already has an owner.")
			return
		}
		a.SaveFailed(w, err)
		return
	}
	audit.LogChange(au, "model", id, what)
	a.Kick()
	reply.SendJSON(w, http.StatusOK, a.view(r.Context(), u, id))
}

// teamExists is whether Grafana has the team (read again once when it's missing from a list that has teams; a read that
// fails or lists none says no at once).
func (a *API) teamExists(ctx context.Context, id string) bool {
	for i := 0; i < 2; i++ {
		if i == 1 {
			a.Access.Forget()
		}
		ids, ok := access.TeamIDs(ctx, a.Access)
		if !ok {
			return false // policy: a read that fails, or lists no team, is not a team that exists, and is not read again
		}
		if ids[id] {
			return true
		}
	}
	return false
}
