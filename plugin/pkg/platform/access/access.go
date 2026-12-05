package access

import (
	"cmp"
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// Who may change what (docs/contributing/design/model-ownership.md): fixed rules on Grafana's org roles and team membership,
// nothing to assign. Everyone reads; a team's members mute its cards; its team admins change its settings, take an
// unowned model for it and, when it owns a model, change that model's settings; org Admins everything. The backend
// decides on each request; the frontend only hides what the user may not change. The teams and their members are
// read as the app's managed service account (teams:read, teams.permissions:read and org.users:read in plugin.json's
// iam: Grafana lists only the members the caller may see) and kept for teamsTTL.

// teamsTTL is how long the teams and their members are reused; a change in Grafana applies after it.
const teamsTTL = 30 * time.Second

// ErrNoGrafana is the app without its service account: it can't read the teams.
var ErrNoGrafana = errors.New("the plugin has no Grafana access (service account) to read the teams")

// Directory reads Grafana's teams and their members.
type Directory interface {
	Teams(ctx context.Context) ([]grafana.Team, error)
	TeamMembers(ctx context.Context, id int64) ([]grafana.TeamMember, error)
}

// Access answers who is in which team, from Grafana's teams read at most every teamsTTL.
type Access struct {
	dir Directory // nil: no service account

	mu      sync.Mutex
	at      time.Time
	teams   []grafana.Team
	members map[int64][]grafana.TeamMember
}

// New answers from Grafana's API as the app's service account; nil: it can't read the teams.
func New(c *grafana.Client) *Access {
	if c == nil {
		return &Access{}
	}
	return &Access{dir: c}
}

// NewFrom answers from any directory (the tests' fake teams).
func NewFrom(d Directory) *Access { return &Access{dir: d} }

// Read is the teams and their members, again from Grafana when older than teamsTTL.
func (a *Access) Read(ctx context.Context) ([]grafana.Team, map[int64][]grafana.TeamMember, error) {
	if a.dir == nil {
		return nil, nil, ErrNoGrafana
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.teams != nil && time.Since(a.at) < teamsTTL {
		return a.teams, a.members, nil
	}
	teams, err := a.dir.Teams(ctx)
	if err != nil {
		return nil, nil, err
	}
	members := map[int64][]grafana.TeamMember{}
	for _, t := range teams {
		m, err := a.dir.TeamMembers(ctx, t.ID)
		if err != nil {
			return nil, nil, err
		}
		members[t.ID] = m
	}
	a.teams, a.members, a.at = teams, members, time.Now()
	return teams, members, nil
}

// Forget drops what was read, so the next check reads Grafana again (after the app created a team, in tests).
func (a *Access) Forget() {
	a.mu.Lock()
	a.teams = nil
	a.mu.Unlock()
}

// staleAfter is how old what was read may be before a check that found no team or no place in it reads Grafana
// again: a team or a member added a moment ago counts at once.
const staleAfter = 200 * time.Millisecond

// refresh Forgets what was read when it's older than staleAfter, and says whether it did (the caller then checks
// again).
func (a *Access) refresh() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.teams == nil || time.Since(a.at) < staleAfter {
		return false
	}
	a.teams = nil
	return true
}

// Role is the user's place in each team, by the team's ID: member, and admin (team admin).
type Role struct{ Member, Admin bool }

// RolesOf are the teams of the user with that login, by team ID. Only the login counts: an email address is the
// user's to set, and may be another person's login.
func (a *Access) RolesOf(ctx context.Context, login string) (map[string]Role, error) {
	_, members, err := a.Read(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]Role{}
	if login == "" {
		return out, nil
	}
	for id, ms := range members {
		for _, m := range ms {
			if strings.EqualFold(m.Login, login) {
				out[strconv.FormatInt(id, 10)] = Role{Member: true, Admin: m.Admin}
			}
		}
	}
	return out, nil
}

// LoginOf is the login the user's teams are looked up by ("" for no user; never the email address).
func LoginOf(u *backend.User) string {
	if u == nil {
		return ""
	}
	return u.Login
}

// NameOf is the name a change or a card shows for the user: login, else email, else name ("" for no user).
func NameOf(u *backend.User) string {
	if u == nil {
		return ""
	}
	return cmp.Or(u.Login, u.Email, u.Name)
}

// IsAdmin is an org Admin.
func IsAdmin(u *backend.User) bool { return u != nil && u.Role == "Admin" }

// MayEditTeam is whether u may change the team's settings: org Admins and the team's admins.
func (a *Access) MayEditTeam(ctx context.Context, u *backend.User, team string) (bool, error) {
	if IsAdmin(u) {
		return true, nil
	}
	r, err := a.RoleIn(ctx, LoginOf(u), team, func(r Role) bool { return r.Admin })
	return r.Admin, err
}

// RoleIn is the login's place in the team, read again from Grafana (refresh) when it hasn't the one it needs.
func (a *Access) RoleIn(ctx context.Context, login, team string, has func(Role) bool) (Role, error) {
	roles, err := a.RolesOf(ctx, login)
	if err == nil && !has(roles[team]) && a.refresh() {
		roles, err = a.RolesOf(ctx, login)
	}
	return roles[team], err
}

// MayMute is whether u may mute the team's cards: org Admins and the team's members.
func (a *Access) MayMute(ctx context.Context, u *backend.User, team string) (bool, error) {
	if IsAdmin(u) {
		return true, nil
	}
	r, err := a.RoleIn(ctx, LoginOf(u), team, func(r Role) bool { return r.Member })
	return r.Member, err
}

// InAnyTeam is whether the login is a member of one of the teams.
func (a *Access) InAnyTeam(ctx context.Context, login string, teams []string) (bool, error) {
	roles, err := a.RolesOf(ctx, login)
	if err != nil {
		return false, err
	}
	for _, t := range teams {
		if roles[t].Member {
			return true, nil
		}
	}
	return false, nil
}

// MayEditModel is whether u may change the model's settings and its subscriptions, and release it: org Admins
// and the owner team's admins. An unowned model (owner "") is changed by org Admins only.
func (a *Access) MayEditModel(ctx context.Context, u *backend.User, owner string) (bool, error) {
	if IsAdmin(u) {
		return true, nil
	}
	if owner == "" {
		return false, nil
	}
	return a.MayEditTeam(ctx, u, owner)
}

// MayTake is whether u may take an unowned model for the team: the team's admins (and org Admins).
func (a *Access) MayTake(ctx context.Context, u *backend.User, team string) (bool, error) {
	return a.MayEditTeam(ctx, u, team)
}
