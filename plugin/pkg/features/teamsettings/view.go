package teamsettings

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// Row is one team on the Models page's Teams tab.
type Row struct {
	ID       string                `json:"id"`
	Name     string                `json:"name"`
	Settings *operations.TeamShown `json:"settings,omitempty"` // nil: not set up
	Member   bool                  `json:"member"`
	Admin    bool                  `json:"admin"`
	// HasAdmin: the team has a team admin; without one only Grafana Admins can set it up
	HasAdmin bool `json:"hasAdmin"`
	// Admins are the team admins' logins, shown to the team's members and Grafana Admins only; AdminCount is for all
	Admins     []string `json:"admins"`
	AdminCount int      `json:"adminCount"`
	// MemberCount is the number of the team's members in Grafana (the team's page lists them: pkg/features/teammembers)
	MemberCount int `json:"memberCount"`
	// Deliveries are the last result of the team's cards by destination ("teams": the bot, "workflow": its Workflow
	// link); a destination that never posted is absent
	Deliveries map[string]records.Delivery `json:"deliveries"`
}

// currentDeliveries are the last results of the destinations the team has now: a result of a channel or Workflow link it
// no longer has says nothing.
func currentDeliveries(all map[string]records.Delivery, s *operations.TeamShown) map[string]records.Delivery {
	out := map[string]records.Delivery{}
	if s == nil {
		return out
	}
	if d, ok := all[card.KindTeams]; ok && s.Channel != "" {
		out[card.KindTeams] = d
	}
	if d, ok := all[card.KindWorkflow]; ok && s.WorkflowSet {
		out[card.KindWorkflow] = d
	}
	if d, ok := all[card.KindEmail]; ok && (len(s.Email) > 0 || s.EmailMembers) {
		out[card.KindEmail] = d
	}
	if d, ok := all[card.KindSlack]; ok && s.Slack != "" {
		out[card.KindSlack] = d
	}
	return out
}

// adminsShown are the team admins as the viewer may see them: their logins for the team's members and Grafana
// Admins, else none (the count says how many there are).
func adminsShown(logins []string, member, admin bool) (names []string, count int) {
	slices.Sort(logins)
	if member || admin {
		return append([]string{}, logins...), len(logins)
	}
	return []string{}, len(logins)
}

// Reply is GET teams/{id}: the team, its settings (none: not set up), its active mutes, and what the user may do.
type Reply struct {
	// Rev is the revision of the team's document (0: not set up): a save sends it back
	Rev      int64                 `json:"rev"`
	ID       string                `json:"id"`
	Name     string                `json:"name"`
	Settings *operations.TeamShown `json:"settings,omitempty"`
	// Owns are the keys of the models the team owns; Subscriptions what the owners subscribed it to
	Owns          []string       `json:"owns"`
	Subscriptions []subscription `json:"subscriptions"`
	Mutes         []teamMute     `json:"mutes"`
	CanEdit       bool           `json:"canEdit"`
	CanMute       bool           `json:"canMute"`
	Member        bool           `json:"member"`
	// Admins are the logins of the team's admins, for its members and Grafana Admins; AdminCount (0: only Grafana
	// Admins set the team up) is for everyone
	Admins     []string `json:"admins"`
	AdminCount int      `json:"adminCount"`
	// Missing are the keys among Owns and Subscriptions of the models no source lists any more, judged by a complete
	// model list (operations.Model.MissingSince): the page marks them Not found and lets the team's admins remove them
	Missing []string `json:"missing,omitempty"`
	// Deliveries: see Row
	Deliveries map[string]records.Delivery `json:"deliveries"`
	// Provisioned are the settings the settings file sets (defaultModels, channel, workflow, contactPoint, email,
	// emailMembers, slack), read-only on the page
	Provisioned []string `json:"provisioned,omitempty"`
	// ProvisionedApi are the settings among them that the settings API locked (the rest is the file's)
	ProvisionedApi []string `json:"provisionedApi,omitempty"`
}

// subscription is one model's subscription of a team: its kind and entities, set by the model's owner team.
type subscription struct {
	ModelID string `json:"modelId"`
	// Rev is the revision of the model's document: a Following save sends it back
	Rev       int64     `json:"rev"`
	Owner     string    `json:"owner,omitempty"`
	OwnerName string    `json:"ownerName,omitempty"`
	Kind      string    `json:"kind"`
	Entities  []string  `json:"entities"`
	All       bool      `json:"all,omitempty"`
	Filter    string    `json:"filter,omitempty"`
	Channel   string    `json:"channel,omitempty"`
	At        time.Time `json:"at,omitzero"`
	// Provisioned: the settings file sets the subscription, so it is read-only on the page
	Provisioned bool `json:"provisioned,omitempty"`
	// ProvisionedApi: the settings API locked it (not the file)
	ProvisionedApi bool `json:"provisionedApi,omitempty"`
}

// teamMute is one of the team's mutes: the key of its card's Mute link and the mute.
type teamMute struct {
	Card string `json:"card"`
	records.Mute
}

// teamOf finds the team of the request's {id} (read again from Grafana when it's not among the teams read, which may
// be older than it); ok false has answered 404.
// view is GET teams/{id}: the team's settings, models, mutes and what the user may do.

func (a *API) view(ctx context.Context, u *backend.User, id, name string) Reply {
	ops := a.Ops.Get()
	rep := Reply{ID: id, Rev: ops.Rev(state.KindTeam, id), Name: name, Mutes: []teamMute{}, Owns: []string{}, Subscriptions: []subscription{}, Admins: []string{}, Deliveries: map[string]records.Delivery{}}
	for _, key := range slices.Sorted(maps.Keys(ops.Models)) {
		m := ops.Models[key]
		if m.Owner == id {
			rep.Owns = append(rep.Owns, key)
		}
		if sub, ok := m.Subscriptions[id]; ok && (len(sub.Entities) > 0 || sub.All) {
			s := subscription{ModelID: key, Rev: ops.Rev(state.KindModel, key), Owner: m.Owner, Kind: sub.Kind, Entities: sub.Entities, All: sub.All,
				Filter: sub.Filter, Channel: sub.Channel, At: sub.At, Provisioned: operations.IsManaged(m.ManagedRows, id) || m.APIRows[id].Locked, ProvisionedApi: m.APIRows[id].Locked && !operations.IsManaged(m.ManagedRows, id)}
			if s.Entities == nil {
				s.Entities = []string{}
			}
			if m.Owner != "" {
				s.OwnerName = a.Names.Team(ctx, a.Access, m.Owner)
			}
			rep.Subscriptions = append(rep.Subscriptions, s)
		}
	}
	rep.Missing = missingOf(ops, id)
	if s, ok := ops.Teams[id]; ok {
		shown := s.Shown(ops.Key(), id, ops.MembersOK(id))
		if s.ContactPoint != "" {
			shown.ContactPointMissing = a.ContactPointMissing(ctx)(s.ContactPoint)
		}
		rep.Settings = &shown
		rep.Provisioned, rep.ProvisionedApi = operations.LockedUnion(s.Managed, s.API)
	}
	rep.Deliveries = currentDeliveries(a.Notifier.Records().Deliveries(id), rep.Settings)
	now := time.Now()
	for group, m := range a.Notifier.Records().AllMutes() {
		team, _ := card.SplitTeamGroup(group)
		if of, copied := card.FollowOf(team); copied {
			team = of
		}
		if team == id && m.Active(now) {
			rep.Mutes = append(rep.Mutes, teamMute{Card: card.MuteKey(group), Mute: *m.Shown()})
		}
	}
	slices.SortFunc(rep.Mutes, func(x, y teamMute) int { return y.At.Compare(x.At) })
	rep.CanEdit, _ = a.Access.MayEditTeam(ctx, u, id)
	rep.CanMute, _ = a.Access.MayMute(ctx, u, id)
	roles, _ := a.Access.RolesOf(ctx, access.LoginOf(u))
	rep.Member = roles[id].Member
	rep.Admins, rep.AdminCount = adminsShown(audit.AdminsOf(ctx, a.Access, id), roles[id].Member, access.IsAdmin(u))
	return rep
}

// missingOf are the keys of the models the team owns or has a subscription to that no source lists any more (the
// prune pass stamps MissingSince only from a complete model list), in key order.
func missingOf(ops operations.Ops, team string) []string {
	var out []string
	for _, key := range slices.Sorted(maps.Keys(ops.Models)) {
		m := ops.Models[key]
		sub, subscribed := m.Subscriptions[team]
		if m.MissingSince != nil && (m.Owner == team || (subscribed && (len(sub.Entities) > 0 || sub.All))) {
			out = append(out, key)
		}
	}
	return out
}
