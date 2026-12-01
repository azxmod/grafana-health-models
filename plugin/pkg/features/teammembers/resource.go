package teammembers

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
	"github.com/azxmod/grafana-health-models/pkg/platform/routes"
)

// Routes mounts the resource.
func (a *API) Routes(mux *http.ServeMux, w routes.Wrap) {
	mux.HandleFunc("GET /teams/{id}/members", w.Reads(a.HandleGet))
}

// HandleGet is GET teams/{id}/members. A team Grafana doesn't have is 404; every other failure is in the reply.
func (a *API) HandleGet(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	teamID, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		reply.Fail(w, http.StatusNotFound, "No such team.")
		return
	}
	out := Reply{Members: []Member{}}
	shown := access.IsAdmin(backend.UserFromContext(ctx)) // known to be a member or an Admin
	teams, members, err := a.Access.Read(ctx)
	switch {
	case err != nil:
		out.Error = "Can't read Grafana's teams: " + err.Error()
	case !slices.ContainsFunc(teams, func(t grafana.Team) bool { return t.ID == teamID }):
		reply.Fail(w, http.StatusNotFound, "No such team.")
		return
	default:
		shown = a.fill(ctx, &out, backend.UserFromContext(ctx), id, members[teamID])
	}
	out.Sync = a.syncOf(ctx, id, out.Members)
	if out.Sync != nil && !shown {
		// The sync's texts can quote Graph's answers: only a viewer known to be a member or an Admin gets them
		out.Sync.Error, out.Sync.Warn = "", ""
	}
	reply.SendJSON(w, http.StatusOK, out)
}

// fill puts the team's members into the reply, or only their number for a viewer who is neither a member nor an Admin.
func (a *API) fill(ctx context.Context, out *Reply, u *backend.User, id string, rows []grafana.TeamMember) bool {
	out.Count = len(rows)
	roles, err := a.Access.RolesOf(ctx, access.LoginOf(u))
	if err != nil {
		log.DefaultLogger.Warn("Reading the viewer's teams failed; the members stay hidden", "team", id, "error", err.Error())
	}
	if !roles[id].Member && !access.IsAdmin(u) {
		out.Hidden = true
		return false
	}
	for _, m := range rows {
		out.Members = append(out.Members, Member{Login: m.Login, Name: m.Name, Email: m.Email, Admin: m.Admin})
	}
	slices.SortFunc(out.Members, func(x, y Member) int {
		return cmp.Or(cmp.Compare(strings.ToLower(x.Login), strings.ToLower(y.Login)), cmp.Compare(x.Login, y.Login))
	})
	return true
}

// syncOf is what the team's group sync did last (nil: the team doesn't sync). The kept team admins are marked in
// members.
func (a *API) syncOf(ctx context.Context, id string, members []Member) *Sync {
	t, ok := a.Ops.Get().Teams[id]
	if !ok || !t.SyncsGroup() {
		return nil
	}
	out := &Sync{Group: t.Group}
	if a.H == nil {
		return out
	}
	d, err := a.H()
	if err != nil {
		out.Error = "Can't read the last sync: " + err.Error()
		return out
	}
	row, found, err := d.GroupSyncOf(ctx, id)
	switch {
	case err != nil:
		out.Error = "Can't read the last sync: " + err.Error()
	case found && row.Group == t.Group:
		at := row.At
		out.At, out.Added, out.Removed, out.NotSignedIn, out.Error, out.Warn = &at, row.Added, row.Removed, row.NotSignedIn, row.Err, row.Warn
		for i := range members {
			members[i].Kept = members[i].Admin && slices.ContainsFunc(row.Kept, func(l string) bool { return strings.EqualFold(l, members[i].Login) })
		}
	}
	return out
}
