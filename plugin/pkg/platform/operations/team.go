package operations

import (
	"maps"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/seal"
)

// The teams' own settings (docs/contributing/design/settings-and-ownership.md), by the Grafana team's ID (renaming a team changes
// nothing), in the operations: where its cards go and its default model. Which models a team owns and is subscribed
// for is the models' (model.go, pkg/engine/ownership); the Owners and owner pages change the teams' settings, with the
// rules of pkg/platform/access.

// Team is one team's settings (src/teams.ts TeamSettings). Channel and Workflow are where its cards go,
// one of them: a Teams channel ID for the bot, or the team's own Workflow link (a secret: sealed in the state
// with the state encryption key, pkg/platform/seal; never read back, only whether it's set and readable).
type Team struct {
	// DefaultModels are the models its people's dashboards list first, in this order (model IDs, each once); the
	// first is what they open on
	DefaultModels []string `json:"defaultModels,omitempty"`
	Channel       string   `json:"channel,omitempty"`
	// TeamsTeam is the Microsoft 365 group's ID of the channel's Teams team (the groupId of the channel's link): where
	// the tags to mention are read
	TeamsTeam string `json:"teamsTeam,omitempty"`
	// Mentions are the Teams tags its cards mention, and when (card.Mention)
	Mentions []card.Mention `json:"mentions,omitempty"`
	Workflow string         `json:"workflow,omitempty"`
	// WorkflowHint is what the pages show of the link: its host and first path segment, saved with it (no query, never
	// derived by opening the link); "" for a link saved before it. WorkflowFrom is the environment variable the settings
	// file read the link from.
	WorkflowHint string `json:"workflowHint,omitempty"`
	WorkflowFrom string `json:"workflowFrom,omitempty"`
	// ContactPoint is the name of a Grafana contact point that its cards, and the copies it follows, also go to as
	// enriched alerts (pkg/features/install, one rule per team)
	ContactPoint string `json:"contactPoint,omitempty"`
	// Email are the addresses its cards are also sent to, as email from the plugin's own SMTP settings
	Email []string `json:"email,omitempty"`
	// EmailMembers says whether its emails also go to the team's members, at their Grafana email addresses; nil (a
	// team saved before the setting) is on
	EmailMembers *bool `json:"emailMembers,omitempty"`
	// Slack is the ID of the Slack channel its cards are also posted to by the Slack app's bot
	Slack string `json:"slack,omitempty"`
	// Group is the object ID of the Entra ID group whose users are the team's members (pkg/features/groupsync). Only the
	// settings file or the API sets it, and the team is synced only while one of them manages it.
	Group string `json:"group,omitempty"`
	// LastChange is who changed the team's settings last
	LastChange *ownership.Change `json:"lastChange,omitempty"`
	// Managed are the settings the settings file declares (the Field* names below): the pages and the API can't
	// change them, the file sets them at each apply. Removing the declaration clears them; the values stay.
	Managed []string `json:"managed,omitempty"`
	// API are the settings the settings API declares (declared.go)
	API *Declared `json:"api,omitempty"`
}

// The team settings the settings file can manage, as Team.Managed and the pages name them.
const (
	FieldDefaultModels = "defaultModels"
	FieldChannel       = "channel"
	FieldWorkflow      = "workflow"
	FieldContactPoint  = "contactPoint"
	FieldEmail         = "email"
	FieldEmailMembers  = "emailMembers"
	FieldSlack         = "slack"
	FieldGroup         = "group"
	FieldMentions      = "mentions"
	FieldOwner         = "owner"
	FieldNotifications = "notifications"
	FieldAlertsSource  = "alertsSource"
)

// IsManaged says whether the settings file manages the setting.
func IsManaged(managed []string, field string) bool {
	for _, f := range managed {
		if f == field {
			return true
		}
	}
	return false
}

// SyncsGroup says the team's members are synced from its Entra ID group: one is named and the settings file or the
// settings API declares it. A declaration that went away stops the sync; the group's ID stays stored.
func (t Team) SyncsGroup() bool {
	return t.Group != "" && (IsManaged(t.Managed, FieldGroup) || t.API.Has(FieldGroup))
}

// MembersEmailed is whether the team's emails also go to its members: on unless the team turned it off.
func (t Team) MembersEmailed() bool { return t.EmailMembers == nil || *t.EmailMembers }

// Workflow link states (TeamShown.WorkflowState); "" is sealed and readable, or not set.
const (
	// LinkPlain: stored unencrypted (saved while no key was set); it works until the key is set and the link is sealed
	LinkPlain = "plain"
	// LinkUnreadable: sealed, and the key is missing or another; the team can't receive through it
	LinkUnreadable = "unreadable"
)

// LinkAAD binds a sealed Workflow link to its team.
func LinkAAD(team string) string { return "workflow:" + team }

// Link opens the Workflow link of team id: its URL ("" when unset or unreadable) and its state.
func (t Team) Link(k seal.Key, id string) (url, state string) {
	if t.Workflow == "" {
		return "", ""
	}
	plain, sealed, err := k.Open(t.Workflow, LinkAAD(id))
	switch {
	case err != nil:
		return "", LinkUnreadable
	case !sealed:
		return plain, LinkPlain
	}
	return plain, ""
}

// Shown is the settings as the resources answer them: the Workflow link only as set or not.
func (t Team) Shown(k seal.Key, id string, members func() bool) TeamShown {
	_, state := t.Link(k, id)
	group := ""
	if t.SyncsGroup() {
		group = t.Group
	}
	return TeamShown{DefaultModels: t.DefaultModels, Channel: t.Channel, TeamsTeam: t.TeamsTeam, Mentions: t.Mentions, WorkflowSet: t.Workflow != "", WorkflowHint: t.WorkflowHint, WorkflowFrom: t.WorkflowFrom, WorkflowState: state,
		ContactPoint: t.ContactPoint, Email: t.Email, EmailMembers: t.MembersEmailed(), EmailViaMembers: len(t.Email) == 0 && t.MembersEmailed() && members != nil && members(), Slack: t.Slack, Group: group, LastChange: t.LastChange}
}

// TeamShown is Team without the secret.
type TeamShown struct {
	DefaultModels []string       `json:"defaultModels,omitempty"`
	Channel       string         `json:"channel,omitempty"`
	TeamsTeam     string         `json:"teamsTeam,omitempty"`
	Mentions      []card.Mention `json:"mentions,omitempty"`
	WorkflowSet   bool           `json:"workflowSet,omitempty"`
	// WorkflowHint: the link's host and first path segment (Team.WorkflowHint); WorkflowFrom: the environment variable
	// the settings file read it from
	WorkflowHint string `json:"workflowHint,omitempty"`
	WorkflowFrom string `json:"workflowFrom,omitempty"`
	// WorkflowState is "plain" (stored unencrypted) or "unreadable" (can't be opened); "" otherwise
	WorkflowState string `json:"workflowState,omitempty"`
	ContactPoint  string `json:"contactPoint,omitempty"`
	// ContactPointMissing: Grafana has no contact point of that name any more (set by the team resources, which read
	// Grafana's list); the team's alerts aren't sent there
	ContactPointMissing bool     `json:"contactPointMissing,omitempty"`
	Email               []string `json:"email,omitempty"`
	// EmailMembers: its emails also go to its members (Team.EmailMembers; always sent, on when never set)
	EmailMembers bool `json:"emailMembers"`
	// EmailViaMembers: the team's only email destination is its members (no addresses, the switch on, the plugin can send email)
	EmailViaMembers bool   `json:"emailViaMembers,omitempty"`
	Slack           string `json:"slack,omitempty"`
	// Group is the Entra ID group the team's members are synced from (shown while the file or the API manages it)
	Group      string            `json:"group,omitempty"`
	LastChange *ownership.Change `json:"lastChange,omitempty"`
}

// Targets are where the team's cards go: its Workflow link posts through it, else the bot to its channel; and its
// contact point, as enriched alerts, besides. None: it can't receive. A Workflow link that can't be opened counts as
// none (unreadable, if set, hears of it).
//
// A team that emails its members (the switch, on unless turned off) has its own marker in its email target
// (card.EmailMembersTarget), so the notifier never takes two teams' member emails for one destination. members says
// whether the plugin can send email and a member has an address to send to: only then a team without listed addresses has the
// email destination.
func (t Team) Targets(k seal.Key, id string, unreadable func(), members func() bool) map[string]string {
	var out map[string]string
	set := func(kind, target string) {
		if out == nil {
			out = map[string]string{}
		}
		out[kind] = target
	}
	url, state := t.Link(k, id)
	if state == LinkUnreadable && unreadable != nil {
		unreadable()
	}
	switch {
	case url != "":
		set(card.KindWorkflow, url)
	case t.Channel != "":
		set(card.KindTeams, t.Channel)
	}
	switch listed := strings.Join(t.Email, ", "); {
	case len(t.Email) > 0 && t.MembersEmailed():
		set(card.KindEmail, listed+", "+card.EmailMembersTarget(id))
	case len(t.Email) > 0:
		set(card.KindEmail, listed)
	case t.MembersEmailed() && members != nil && members():
		set(card.KindEmail, card.EmailMembersTarget(id))
	}
	if t.Slack != "" {
		set(card.KindSlack, t.Slack)
	}
	if t.ContactPoint != "" {
		set(card.KindEnriched, t.ContactPoint)
	}
	return out
}

// Destinations are where each team's cards go (ownership.Destinations): only teams that can receive are in it.
func (o Ops) Destinations() ownership.Destinations {
	d := ownership.Destinations{}
	for _, id := range o.teamIDs() {
		t := o.Teams[id] // a team that was never saved is the default one: it emails its members
		var warn func()
		if o.unreadable != nil {
			warn = func() { o.unreadable(id) }
		}
		if tg := t.Targets(o.key, id, warn, o.MembersOK(id)); tg != nil {
			d[id] = tg
		}
	}
	return d
}

// MembersUnreachable is whether the team emails its members, lists no address, and none of its members has one: the
// plugin can send email, so it has nobody to send to (Diagnostics says so).
func (o Ops) MembersUnreachable(team string) bool {
	t := o.Teams[team]
	return o.emailChannel && len(t.Email) == 0 && t.MembersEmailed() && o.membersReach != nil && !o.membersReach(team)
}

// MembersOK says, for a team, whether it has an email destination through its members: the plugin can send email and a
// member has an address (a read that failed counts as one).
func (o Ops) MembersOK(team string) func() bool {
	return func() bool { return o.emailChannel && (o.membersReach == nil || o.membersReach(team)) }
}

// teamIDs are the teams with settings and, when the plugin can send email, the teams that own, act on or follow a
// model without any: the default team emails its members.
func (o Ops) teamIDs() []string {
	ids := map[string]bool{}
	for id := range o.Teams {
		ids[id] = true
	}
	if o.emailChannel {
		for _, m := range o.Models {
			if m.Owner != "" {
				ids[m.Owner] = true
			}
			for id := range m.Subscriptions {
				ids[id] = true
			}
		}
	}
	return slices.Collect(maps.Keys(ids))
}

// TeamsForNotifier are the teams that can receive cards, as the notifier posts to them (sorted by ID).
func (o Ops) TeamsForNotifier() []notify.Team {
	var out []notify.Team
	d := o.Destinations()
	for _, id := range slices.SortedFunc(maps.Keys(d), ownership.CompareIDs) {
		t := notify.Team{ID: id, Targets: d[id], Mentions: o.Teams[id].Mentions}
		// The channel's team (group ID) goes with the team's own channel, whatever else the targets hold
		if g := o.Teams[id].TeamsTeam; g != "" && d[id][card.KindTeams] != "" && d[id][card.KindTeams] == o.Teams[id].Channel {
			t.Spaces = map[string]string{card.KindTeams: g}
		}
		out = append(out, t)
	}
	return out
}
