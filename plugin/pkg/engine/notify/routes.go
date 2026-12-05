package notify

import (
	"log/slog"
	"maps"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// Who gets a card (docs/contributing/design/model-ownership.md, "Who gets a card"; pkg/engine/ownership decides): the model's owner and
// the teams subscribed (Assigned) to the alert's entity that can receive, each its own card (one per channel target); nobody,
// and the notification is logged, when none can. A team's card, its mute and
// what a mute holds back are the team's own: they are kept under the team's group (card.TeamGroup).

// Team is a Grafana team as the notifier posts to it (pkg/app keeps the teams' settings in the operations): its ID
// and its target in each channel kind (card.KindTeams: a Teams channel ID for the bot; card.KindWorkflow: the team's
// own Workflow link; card.KindEnriched: the name of its Grafana contact point, besides either). Only teams with a
// target are listed.
type Team struct {
	ID      string
	Targets map[string]string
	// Mentions are the tags its cards mention in the Teams bot's channel
	Mentions []card.Mention
	// Spaces are where the team's own target of a kind sits in its chat (card.Notice.Space; Teams: the channel's team's
	// group ID), by kind; a kind without one is absent. They hold for the team's own targets only (spaceOf).
	Spaces map[string]string
}

// route is the teams a notification's cards go to, by the lead alert's model_id and entity labels. The "can't read
// Azure" card (alertname DatasourceError, of no model) goes to the teams that own a model and can receive, else to every team that can;
// only to teams with a chat (a contact point alone gets no enriched alert for it: the open cards leave it out).
func (o Operations) route(p card.Payload) []Team {
	lead, _ := p.Lead()
	if lead.Labels["alertname"] == "DatasourceError" && lead.Labels["model_id"] == "" {
		if teams := chatTeams(o.routeAll(p)); len(teams) > 0 {
			return teams
		}
		return chatTeams(o.Teams)
	}
	return o.routeAll(p)
}

// chatTeams are the teams with a target other than a contact point, without that target.
func chatTeams(teams []Team) []Team {
	var out []Team
	for _, t := range teams {
		chat := map[string]string{}
		for k, v := range t.Targets {
			if k != card.KindEnriched {
				chat[k] = v
			}
		}
		if len(chat) > 0 {
			t.Targets = chat
			out = append(out, t)
		}
	}
	return out
}

func (o Operations) routeAll(p card.Payload) []Team {
	lead, _ := p.Lead()
	model, entity := lead.Labels["model_id"], lead.Labels["entity"]
	var ids []string
	switch {
	case lead.Labels["alertname"] == "DatasourceError" && model == "":
		if o.Owners != nil {
			ids = o.Owners()
		}
		if len(ids) == 0 {
			return o.Teams
		}
	case o.Route != nil:
		ids = o.Route(model, entity)
	default:
		return o.Teams
	}
	var teams []Team
	var targets map[string]map[string]string
	if o.Targets != nil && model != "" {
		targets = o.Targets(model, entity)
	}
	for _, t := range o.Teams {
		if slices.Contains(ids, t.ID) {
			if tg, ok := targets[t.ID]; ok {
				t.Targets = tg // the subscription's channel for this model
			}
			teams = append(teams, t)
		}
	}
	if len(teams) == 0 && model == "" && lead.Labels["alertname"] == "DatasourceError" {
		// No owner can receive it: every team that can does
		return o.Teams
	}
	return teams
}

// dest is one card of a notification: the team it's for, the channel kind and the team's target there. post false: only an open card is updated (the team
// no longer gets the group's cards), nothing new is posted.
type dest struct {
	team, kind, target string
	// space is the target's place in the chat (Team.Spaces), "" when not known
	space string
	post  bool
}

// group is the notification group as this destination's card keeps it.
func (d dest) group(p card.Payload) string { return card.TeamGroup(d.team, card.GroupKey(p)) }

// destinations are the cards a notification goes to, sorted: each routed team in each channel it has a target in (its
// contact point included), the Following copies, and every open card of the group the routing no longer names (updated until it resolves).
// Two cards for one target (kind and channel, address or link) are one: an acting team's card wins over the owner's, a
// card over a copy; an owner that follows its own model gets no copy.
// only, when not nil, keeps the destinations of that one team (a held notification released for it).
func (n *Notifier) destinations(p card.Payload, only *string) []dest {
	teams := n.operations().route(p)
	var out []dest
	seen := map[string]bool{}
	add := func(d dest) {
		k := records.CardKeyOf(d.kind, d.group(p))
		if seen[k] || (only != nil && d.team != *only) {
			return
		}
		seen[k] = true
		out = append(out, d)
	}
	// The cards to post, ranked by who has them: 0 an acting team, 1 the owner, 2 a copy
	type candidate struct {
		d    dest
		rank int
	}
	var cands []candidate
	for _, t := range teams {
		rank := 0
		if n.modeOf(t.ID, p) == card.ModeOwner {
			rank = 1
		}
		for _, kind := range slices.Sorted(maps.Keys(t.Targets)) {
			if _, ok := n.channels[kind]; ok && t.Targets[kind] != "" {
				cands = append(cands, candidate{dest{team: t.ID, kind: kind, target: t.Targets[kind], post: true, space: n.spaceOf(t.ID, kind, t.Targets[kind])}, rank})
			}
		}
	}
	lead, _ := p.Lead()
	owner := ""
	if f := n.operations().OwnerTeam; f != nil {
		owner = f(lead.Labels["model_id"])
	}
	for _, d := range n.copiesOf(p) {
		if plain, _ := card.FollowOf(d.team); owner == "" || plain != owner {
			cands = append(cands, candidate{d, 2})
		}
	}
	best := map[string]int{}
	for _, c := range cands {
		k := c.d.kind + "|" + c.d.target
		if r, ok := best[k]; !ok || c.rank < r {
			best[k] = c.rank
		}
	}
	taken := map[string]bool{}
	for _, c := range cands {
		k := c.d.kind + "|" + c.d.target
		if c.rank == best[k] && !taken[k] {
			taken[k] = true
			add(c.d)
		}
	}
	base := card.GroupKey(p)
	for _, key := range slices.Sorted(maps.Keys(n.messages.Open())) {
		kind, group, _ := strings.Cut(key, "|")
		if team, g := card.SplitTeamGroup(group); g == base {
			add(dest{team: team, kind: kind})
		}
	}
	n.noteRoute(p, len(teams) > 0)
	return out
}

// sortedKinds are a team's target kinds, sorted.
func sortedKinds(targets map[string]string) []string { return slices.Sorted(maps.Keys(targets)) }

// spaceOf is where the team's target of the kind sits in its chat (Team.Spaces), when the target is the team's own: a
// model subscription's channel replaces the team's, and the team's space says nothing about it. "" when not known.
func (n *Notifier) spaceOf(teamID, kind, target string) string {
	for _, t := range n.operations().Teams {
		if t.ID == teamID && t.Targets[kind] == target {
			return t.Spaces[kind]
		}
	}
	return ""
}

// noteRoute logs a firing notification that no team gets; Diagnostics names such an entity from the stored incidents.
func (n *Notifier) noteRoute(p card.Payload, routed bool) {
	lead, firing := p.Lead()
	if routed || !firing {
		return
	}
	slog.Warn("No team gets this alert's cards: neither the model's owner nor a team that acts on the entity can receive",
		"model", lead.Labels["model"], "entity", lead.Labels["entity"])
}
