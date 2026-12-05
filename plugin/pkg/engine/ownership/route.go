package ownership

import "slices"

// Destinations are where each team's cards go, by team ID: its target in each channel kind (a Teams channel ID for
// the bot, or the team's own Workflow link). A team with none can't receive.
type Destinations map[string]map[string]string

// CanReceive is whether the team has a channel, a Workflow link or a contact point.
func (d Destinations) CanReceive(team string) bool { return len(d[team]) > 0 }

// Routed is one team that gets a card, with where it goes. Owner: it gets the card as the model's owner and does not
// also act on the entity (a team that does both gets one card, as an acting team).
type Routed struct {
	Team    string
	Targets map[string]string
	Owner   bool
}

// receives is whether the team's cards of the model have somewhere to go: the team can receive, or the subscription
// has a channel for the model. The one rule of Route, Copies and ProblemsOf.
func (d Destinations) receives(team string, sub Subscription) bool {
	return d.CanReceive(team) || sub.Channel != ""
}

// targets are where the team's cards of the model go: its destinations, or the subscription's channel for the model
// (a Teams channel, for the bot) instead.
func (d Destinations) targets(team string, sub Subscription) map[string]string {
	if sub.Channel != "" {
		// Only the Teams channel is replaced; the team's contact point still gets the card
		out := map[string]string{TargetTeams: sub.Channel}
		if cp := d[team][TargetEnriched]; cp != "" {
			out[TargetEnriched] = cp
		}
		return out
	}
	return d[team]
}

// TargetTeams and TargetEnriched are the keys of a Teams channel ID and of a contact point's name in a team's targets
// (card.KindTeams and card.KindEnriched, which this package must not import).
const (
	TargetTeams    = "teams"
	TargetEnriched = "enriched"
)

// Route is the teams that get the card for an entity of the model (entity "": the model itself): the owner, and each
// team with an Assigned subscription for it, each in its own channel; a team that is both gets one card. A team
// without a destination (and, for a subscription, without a channel for the model) doesn't count. Nobody when neither
// the owner nor an acting team can receive.
func Route(m Model, d Destinations, entity string) []Routed {
	var out []Routed
	acting := false
	for _, team := range m.ActFor(entity) {
		if sub := m.Subscriptions[team]; d.receives(team, sub) {
			out = append(out, Routed{Team: team, Targets: d.targets(team, sub)})
			acting = acting || team == m.Owner
		}
	}
	if m.Owner != "" && !acting && d.CanReceive(m.Owner) {
		out = append([]Routed{{Team: m.Owner, Targets: d[m.Owner], Owner: true}}, out...)
	}
	return out
}

// Copy is one Following team that gets a copy of the card, with where it goes and its filter.
type Copy struct {
	Team    string
	Targets map[string]string
	Filter  string
}

// Copies are the Following teams that can receive and cover the entity (entity "": the model itself), whatever Route
// decided: a copy never takes a card from anyone, and a team that is routed a card as well gets both.
func Copies(m Model, d Destinations, entity string) []Copy {
	var out []Copy
	for _, team := range m.FollowFor(entity) {
		if sub := m.Subscriptions[team]; d.receives(team, sub) {
			out = append(out, Copy{Team: team, Targets: d.targets(team, sub), Filter: sub.Filter})
		}
	}
	return out
}

// Owners are the teams that own any of the models (sorted, each once), for what has no model: the card that says
// the datasource can't read Azure.
func Owners(models map[string]Model) []string {
	var out []string
	for _, m := range models {
		if m.Owner != "" && !slices.Contains(out, m.Owner) {
			out = append(out, m.Owner)
		}
	}
	SortIDs(out)
	return out
}

// Problems are where a model's cards can't go, for the Diagnostics lines.
type Problems struct {
	// AssignedWithoutChannel are Assigned teams that can't receive (no channel of their own, none for the model): they get no cards
	AssignedWithoutChannel []string
	// OwnerWithoutChannel: the owner can't receive: it gets no cards
	OwnerWithoutChannel bool
	// FollowingWithoutChannel are Following teams that can't receive (as above): they get no copies
	FollowingWithoutChannel []string
}

// ProblemsOf is what is wrong with where the model's cards go.
func ProblemsOf(m Model, d Destinations) Problems {
	p := Problems{AssignedWithoutChannel: []string{}, FollowingWithoutChannel: []string{}}
	for _, team := range m.ActTeams() {
		if !d.receives(team, m.Subscriptions[team]) {
			p.AssignedWithoutChannel = append(p.AssignedWithoutChannel, team)
		}
	}
	for _, team := range m.FollowTeams() {
		if !d.receives(team, m.Subscriptions[team]) {
			p.FollowingWithoutChannel = append(p.FollowingWithoutChannel, team)
		}
	}
	p.OwnerWithoutChannel = m.Owner != "" && !d.CanReceive(m.Owner)
	return p
}
