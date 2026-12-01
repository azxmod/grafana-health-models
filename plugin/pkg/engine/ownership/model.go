package ownership

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// Model is one model's ownership as the operations keep it (models.<key>): embedded in the model's settings, so
// its JSON fields sit next to the alerts source.
type Model struct {
	// Owner is the Grafana team ID that answers for the model ("": unowned)
	Owner string `json:"owner,omitempty"`
	// Subscriptions are the teams the owner subscribed to entities of the model, by team ID
	Subscriptions map[string]Subscription `json:"subscriptions,omitempty"`
	// Notifications is whether the model's cards are posted: on unless set off, whoever owns the model
	Notifications *bool `json:"notifications,omitempty"`
	// LastChange is who changed the model's settings or subscriptions last, and what (overwritten each time)
	LastChange *Change `json:"lastChange,omitempty"`
	// OwnerChange is who took, removed or set the owner last, and what: only those actions write it
	OwnerChange *Change `json:"ownerChange,omitempty"`
}

// Subscription kinds. Assigned: the team gets the card of its entities with Acknowledge, Mute and Resolve, next to
// the owner's card. Following: a read-only copy of the card in the team's channel, on top of
// whatever the routing decided.
const (
	KindAssigned  = "assigned"
	KindFollowing = "following"
)

// What a Following subscription lets start a copy: everything the model alerts on, Unhealthy only, or commitments
// only. The filter decides only whether a copy starts; an open copy gets every update.
const (
	FilterAll         = "all"
	FilterUnhealthy   = "unhealthy"
	FilterCommitments = "commitments"
)

// Subscription is one team's subscription to a model: what kind, and which entities (exactly these; nothing passes
// down the graph).
type Subscription struct {
	Kind     string   `json:"kind"`
	Entities []string `json:"entities"`
	// All (Following only): the model, entities added later included; Entities is then empty
	All bool `json:"all,omitempty"`
	// Filter (Following only): FilterAll (when empty), FilterUnhealthy or FilterCommitments
	Filter string `json:"filter,omitempty"`
	// Channel is a Teams channel ID for this model's cards or copies instead of the team's channel ("": the team's)
	Channel string `json:"channel,omitempty"`
	// At is when the owner last changed this subscription
	At time.Time `json:"at,omitempty,omitzero"`
}

// same is whether two subscriptions say the same (the time apart).
func (s Subscription) same(o Subscription) bool {
	return s.Kind == o.Kind && s.All == o.All && s.Filter == o.Filter && s.Channel == o.Channel && slices.Equal(s.Entities, o.Entities)
}

// Change is the last change of a model or a team: who (the Grafana login), when and what ("notifications off",
// "owner set to Platform team").
type Change struct {
	By   string    `json:"by"`
	At   time.Time `json:"at"`
	What string    `json:"what"`
}

// Changed is the model with its last change set; what "" leaves it as it was.
func (m Model) Changed(by, what string, at time.Time) Model {
	if what != "" {
		m.LastChange = &Change{By: by, At: at.UTC(), What: what}
	}
	return m
}

// OwnerChanged is the model with its owner's last change set (take, remove, set).
func (m Model) OwnerChanged(by, what string, at time.Time) Model {
	m.OwnerChange = &Change{By: by, At: at.UTC(), What: what}
	return m
}

// Posting is whether the model's cards are posted: on unless switched off, with or without an owner.
func (m Model) Posting() bool { return m.Notifications == nil || *m.Notifications }

// ActFor are the teams with an Assigned subscription that covers the entity, sorted.
func (m Model) ActFor(entity string) []string {
	var out []string
	for team, sub := range m.Subscriptions {
		if sub.Kind == KindAssigned && entity != "" && slices.Contains(sub.Entities, entity) {
			out = append(out, team)
		}
	}
	SortIDs(out)
	return out
}

// Covers is whether the subscription covers the entity (entity "": the model itself, which only a Following of All
// entities covers).
func (s Subscription) Covers(entity string) bool {
	return s.All || (entity != "" && slices.Contains(s.Entities, entity))
}

// FollowFor are the teams with a Following subscription that covers the entity (entity "": the model itself), sorted.
func (m Model) FollowFor(entity string) []string {
	var out []string
	for team, sub := range m.Subscriptions {
		if sub.Kind == KindFollowing && sub.Covers(entity) {
			out = append(out, team)
		}
	}
	SortIDs(out)
	return out
}

// FollowTeams are all the teams with a Following subscription, sorted.
func (m Model) FollowTeams() []string { return m.teamsOf(KindFollowing) }

// ActTeams are all the teams with an Assigned subscription, sorted.
func (m Model) ActTeams() []string { return m.teamsOf(KindAssigned) }

// SubscribedTeams are all the subscribed teams, whatever the kind, sorted.
func (m Model) SubscribedTeams() []string { return m.teamsOf("") }

func (m Model) teamsOf(kind string) []string {
	var out []string
	for team, sub := range m.Subscriptions {
		if kind == "" || sub.Kind == kind {
			out = append(out, team)
		}
	}
	SortIDs(out)
	return out
}

// Key is a model's key in the operations: its ID in lower case.
func Key(modelID string) string { return strings.ToLower(strings.TrimSpace(modelID)) }

// SortIDs sorts team IDs: numbers by value, then the rest as text.
func SortIDs(ids []string) { slices.SortFunc(ids, CompareIDs) }

// CompareIDs orders team IDs: numbers by value, before the rest, which go as text.
func CompareIDs(a, b string) int {
	x, errA := strconv.ParseInt(a, 10, 64)
	y, errB := strconv.ParseInt(b, 10, 64)
	switch {
	case errA == nil && errB == nil && x != y:
		if x < y {
			return -1
		}
		return 1
	case errA == nil && errB != nil:
		return -1
	case errA != nil && errB == nil:
		return 1
	}
	return strings.Compare(a, b)
}

// Assigned are Assigned subscriptions for the entities of each team (team ID to entity IDs).
func Assigned(entities map[string][]string) map[string]Subscription {
	out := make(map[string]Subscription, len(entities))
	for team, e := range entities {
		out[team] = Subscription{Kind: KindAssigned, Entities: e}
	}
	return out
}
