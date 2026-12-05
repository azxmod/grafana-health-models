package notify

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// An escalation is not a recovery. A source that raises an alert per state (the plugin's own from health states, or
// Azure's) resolves the Degraded alert and raises the Unhealthy one, and the two notifications can come apart by
// minutes: the resolve alone would close the card with "Recovered" and the next alert would open another. So a resolve
// of an open card is held while the card's entity is still Degraded or Unhealthy in the model: the card's record keeps
// when (Timeline.ResolveHeld) and the resolved alerts (Timeline.ResolveAlerts), so it survives a stop. The next alert of
// the card ends the wait, and the card is updated as the escalation it is; when none comes within resolveGrace the
// watcher closes the card with the resolve it kept, retrying each round until the close works. While notifications are
// off the watcher doesn't run: a held card closes when they are on again.

// resolveGrace is how long a held resolve waits for the next alert of its card.
const resolveGrace = 5 * time.Minute

// unreadableLimit is how long after a resolve was held its card waits for a model that can't be read (deleted, or its
// source down) before it closes as "alert no longer active": it is counted from the hold in the record, so a restart
// doesn't start it again.
const unreadableLimit = time.Hour

// graphTimeout bounds the read of the entity's state that decides a hold.
const graphTimeout = 10 * time.Second

// holdResolve says whether the notification, a resolve, was held: an open card of its group's entity is still failing
// in the model. Nothing is held when the model can't be read or the record can't be saved, so a resolve is never lost
// to an error: it takes the normal path.
func (n *Notifier) holdResolve(ctx context.Context, p card.Payload) bool {
	lead, firing := p.Lead()
	entity := lead.Labels["entity"]
	if firing || n.pics.Graphs == nil || lead.Labels["model_id"] == "" || entity == "" || lead.Labels["alertname"] == "DatasourceError" ||
		lead.Labels["test"] == "true" || lead.Labels["demo"] != "" {
		return false
	}
	var keys []string
	n.mu.Lock()
	for _, d := range n.destinations(p, nil) {
		key := records.CardKeyOf(d.kind, d.group(p))
		if c, ok := n.messages.Get(key); ok && !c.Resolved && c.Closed == nil && c.Timeline != nil {
			// (a card of a channel that can't be redrawn is never closed by the watcher, so no resolve is held for it)
			if _, updates := n.channels[c.Kind].(card.Updater); updates {
				keys = append(keys, key)
			}
		}
	}
	n.mu.Unlock()
	if len(keys) == 0 {
		return false
	}
	if failing, ok := n.entityFailing(ctx, lead.Labels["model_id"], entity); !ok || !failing {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	now := time.Now() // one time for the group's cards: the close names it
	held := false
	for _, key := range keys {
		c, ok := n.messages.Get(key)
		if !ok || c.Resolved || c.Timeline == nil {
			continue
		}
		held = true
		if !c.Timeline.ResolveHeld.IsZero() {
			continue
		}
		tl := c.Timeline.Clone()
		tl.ResolveHeld, tl.ResolveAlerts = now, p.Alerts
		c.Timeline = tl
		if err := n.messages.Put(key, c); err != nil {
			slog.Warn("Saving the held resolve failed; the resolve goes on", "error", err)
			return false
		}
	}
	if held {
		slog.Info("A resolve is held: its entity still fails in the model", "group", card.GroupKey(p), "entity", entity)
	}
	return held
}

// entityFailing says whether the entity is Degraded or Unhealthy in the model now; ok is false when the model can't be
// read.
func (n *Notifier) entityFailing(ctx context.Context, modelID, entity string) (failing, ok bool) {
	if n.pics.Graphs == nil || modelID == "" || entity == "" {
		return false, false
	}
	readCtx, cancel := context.WithTimeout(ctx, graphTimeout)
	defer cancel()
	nodes, _, err := graph.ReadModel(readCtx, n.pics.Graphs, modelID)
	if err != nil {
		return false, false
	}
	for _, node := range nodes {
		if strings.EqualFold(node.ID, entity) {
			failing = node.State == "Degraded" || node.State == "Unhealthy"
		}
	}
	return failing, true
}

// heldCtx marks a close of held resolves: the time the cards were held, which postOrUpdate checks under the lock.
type heldCtx struct{}

// closeHeld closes a card whose held resolve waited resolveGrace without another alert: the resolve it kept goes through
// the notifier as the notification it was, with its end time. The hold stays in the record until the close has worked
// (the update of the card clears it), so a failure is tried again in the next round; an alert that came meanwhile
// ends the hold, and postOrUpdate drops the kept resolve when the record's hold isn't the one it was made for.
func (n *Notifier) closeHeld(ctx context.Context, key string) {
	n.mu.Lock()
	c, ok := n.messages.Get(key)
	if !ok || c.Resolved || c.Payload == nil || c.Timeline == nil || c.Timeline.ResolveHeld.IsZero() || time.Since(c.Timeline.ResolveHeld) < resolveGrace {
		n.mu.Unlock()
		return
	}
	held, kept := c.Timeline.ResolveHeld, c.Timeline.ResolveAlerts
	n.mu.Unlock()
	// No alert came in the grace and the entity still fails: it has no alert for its state (its alert was removed, or it
	// moved to a state it has none for), it didn't recover. The card closes for that. A model that can't be read leaves
	// the card as it is, asked again in the next round, for unreadableLimit; then it closes as gone. Both closes check
	// that the hold is still the one read (an alert that came meanwhile keeps the card).
	lead, _ := c.Payload.Lead()
	failing, readable := n.entityFailing(ctx, lead.Labels["model_id"], lead.Labels["entity"])
	if !readable {
		if time.Since(held) < unreadableLimit {
			return
		}
		if err := n.endCardHeld(ctx, key, card.WhyGone, held); err != nil {
			slog.Warn("Closing the card of a model that can't be read failed; trying again", "card", key, "error", err)
		}
		return
	}
	if failing {
		if err := n.endCardHeld(ctx, key, card.WhyNoAlert, held); err != nil {
			slog.Warn("Closing the card whose entity has no alert any more failed; trying again", "card", key, "error", err)
		}
		return
	}
	p := *c.Payload
	p.Status = "resolved"
	p.Alerts = make([]card.Alert, len(c.Payload.Alerts))
	copy(p.Alerts, c.Payload.Alerts)
	if len(kept) > 0 {
		p.Alerts = make([]card.Alert, len(kept))
		copy(p.Alerts, kept)
	}
	for i := range p.Alerts {
		p.Alerts[i].Status = "resolved"
		if p.Alerts[i].EndsAt.IsZero() {
			p.Alerts[i].EndsAt = held
		}
	}
	img, path := n.imagesOf(ctx, p, true)
	if err := n.send(context.WithValue(ctx, heldCtx{}, held), p, img, path); err != nil {
		slog.Warn("Closing the card of a held resolve failed; trying again", "card", key, "error", err)
	}
}

// staleHeld is whether a close of held resolves is out of date for the card: the hold it was made for is gone (an alert
// came and the card went on) or is another one. n.mu held.
func staleHeld(ctx context.Context, c records.Card, key string) bool {
	held, ok := ctx.Value(heldCtx{}).(time.Time)
	if !ok || isCopyKey(key) {
		return false
	}
	return c.Timeline == nil || !c.Timeline.ResolveHeld.Equal(held)
}
