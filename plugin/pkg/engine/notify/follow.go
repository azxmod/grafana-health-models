package notify

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
)

// Following copies (docs/contributing/design/model-ownership.md, "Following subscriptions"): a team that follows a model or some of its
// entities gets a copy of every card the model raises for them, in its channel, on top of the routing: the same content
// as the card, the Following label, no Acknowledge, Mute or Resolve. A copy is a destination of its own, with
// its own group (card.FollowTeam: "team:follow:<team>|<model>|<entity>"), record, mute and held notification, so it is
// never shared with the acting card, and the routing never sees it.
//
// The subscription's filter decides only whether a copy starts (a firing notification and no open copy): an open copy
// is updated by every notification of its group and closed by the resolve, like any open card.

// admits is whether a Following subscription's filter lets a notification start a copy: Unhealthy only needs the lead
// alert's state, commitments only needs to know whether the entity is a commitment.
func admits(filter, state string, commitment bool) bool {
	switch filter {
	case ownership.FilterUnhealthy:
		return state == "Unhealthy"
	case ownership.FilterCommitments:
		return commitment
	}
	return true
}

// copiesOf are the Following copies a notification goes to: each team that follows the alert's entity and can receive,
// in each channel it has a target in (the subscription's channel overrides the team's). post is whether the filter
// lets the notification start a copy; an open copy is updated whatever the filter says (destinations adds those).
// The "can't read Azure" card (no model) has no copies.
func (n *Notifier) copiesOf(p card.Payload) []dest {
	lead, firing := p.Lead()
	model, entity := lead.Labels["model_id"], lead.Labels["entity"]
	copies := n.operations().Copies
	if copies == nil || model == "" || lead.Labels["alertname"] == "DatasourceError" {
		return nil
	}
	var out []dest
	for _, c := range copies(model, entity) {
		admitted := firing && admits(c.Filter, lead.Labels["state"], n.commitments.get(model, entity))
		for _, kind := range sortedKinds(c.Targets) {
			ch, ok := n.channels[kind]
			if !ok || c.Targets[kind] == "" {
				continue
			}
			team := card.FollowTeam(c.Team)
			post := admitted
			if _, updates := ch.(card.Updater); !updates {
				// A channel that only posts gets the copy anew per change once the incident's copy started (a post
				// not yet resolved), the resolve too; a resolve of an incident whose copy never started posts nothing
				rec, has := n.messages.Get(records.CardKeyOf(kind, card.TeamGroup(team, card.GroupKey(p))))
				started := has && !rec.Resolved
				if firing {
					post = admitted || started
				} else {
					post = started
				}
			}
			out = append(out, dest{team: team, kind: kind, target: c.Targets[kind], post: post, space: n.spaceOf(c.Team, kind, c.Targets[kind])})
		}
	}
	return out
}

// IsCopyKey is whether a card key is a Following copy's (the Resolve page refuses it).
func IsCopyKey(key string) bool { return isCopyKey(key) }

// isCopyKey is whether a card key is a Following copy's.
func isCopyKey(key string) bool {
	_, ok := card.FollowOf(TeamOfKey(key))
	return ok
}

// commitmentTTL is how long a read of whether an entity is a commitment is used again, and commitmentWait how long a
// notification waits for the model's graph before it goes on without it: a slow graph never holds other teams' cards.
const (
	commitmentTTL  = 15 * time.Second
	commitmentWait = 3 * time.Second
)

// commitmentCache remembers whether an entity is a commitment, read from the model's graph before a notification is
// sent (warm), for the destinations' filter (which runs under the notifier's lock and must not read the graph).
type commitmentCache struct {
	mu sync.Mutex
	m  map[string]commitmentRead
}

type commitmentRead struct {
	is bool
	at time.Time
}

func commitmentKey(model, entity string) string { return strings.ToLower(model + "|" + entity) }

// get is the last read (stale or not); false when there never was one.
func (c *commitmentCache) get(model, entity string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.m[commitmentKey(model, entity)].is
}

// fresh is whether the last read is younger than commitmentTTL.
func (c *commitmentCache) fresh(model, entity string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.m[commitmentKey(model, entity)]
	return ok && time.Since(r.at) < commitmentTTL
}

func (c *commitmentCache) set(model, entity string, is bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]commitmentRead{}
	}
	c.m[commitmentKey(model, entity)] = commitmentRead{is, time.Now()}
}

// warmCommitment reads whether the notification's entity is a commitment when a follower filters by commitments
// (the model's graph: slow, so before the lock), and remembers it for commitmentTTL: a notification within it reads
// nothing. The read waits at most commitmentWait; a graph that can't be read in time keeps the last value read, and
// without one the entity is no commitment, so no copy starts for this notification (the next one tries again).
func (n *Notifier) warmCommitment(ctx context.Context, p card.Payload) {
	lead, firing := p.Lead()
	model, entity := lead.Labels["model_id"], lead.Labels["entity"]
	copies := n.operations().Copies
	if !firing || copies == nil || model == "" || entity == "" || n.commitments.fresh(model, entity) {
		return
	}
	need := false
	for _, c := range copies(model, entity) {
		need = need || c.Filter == ownership.FilterCommitments
	}
	if !need {
		return
	}
	read := n.graphs
	if read == nil {
		if n.pics.Graphs == nil {
			return
		}
		read = graph.ModelGraph(n.pics.Graphs)
	}
	ctx, cancel := context.WithTimeout(ctx, commitmentWait)
	defer cancel()
	nodes, _, err := read(ctx, model)
	if err != nil {
		slog.Warn("Reading the model's graph for a Following filter failed; a copy for commitments only starts only if the entity was read as a commitment before", "model", model, "error", err)
		return
	}
	for _, node := range nodes {
		if strings.EqualFold(node.ID, entity) || strings.EqualFold(node.Title, entity) {
			n.commitments.set(model, entity, node.Commitment)
			return
		}
	}
}

// closeCopies closes the open Following copies of the card's incident (the card was closed with Resolve while its alert
// fires): each is stored resolved, closed and stale, and the watcher redraws it (redrawStale). The records are written
// before any message is changed, as for the card.
func (n *Notifier) closeCopies(cardKey, by, reason string, now time.Time) {
	_, base := card.SplitTeamGroup(records.GroupOfKey(cardKey))
	for key, c := range n.messages.Open() {
		team, group := card.SplitTeamGroup(records.GroupOfKey(key))
		if _, copied := card.FollowOf(team); !copied || group != base || c.Payload == nil {
			continue
		}
		c.Resolved, c.Closed, c.Phase, c.At, c.Stale = true, &card.Closed{By: by, At: now, Reason: reason}, "resolved", now, true
		if err := n.messages.Put(key, c); err != nil {
			slog.Warn("Closing a Following copy with its card failed", "card", key, "error", err)
		}
	}
}

// InFollowChannel is whether the message is in a channel only Following copies go to (Operations.FollowChannels).
func (n *Notifier) InFollowChannel(ref card.Ref) bool {
	loc, ok := n.channels[ref.Kind].(card.Locator)
	if !ok || n.operations().FollowChannels == nil {
		return false
	}
	for _, ch := range n.operations().FollowChannels() {
		if loc.InTarget(ref, ch) {
			return true
		}
	}
	return false
}
