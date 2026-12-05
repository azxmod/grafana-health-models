package notify

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/endings"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// A card that ends without its commitment recovering is closed for a reason (endings.Why), never as recovered: Grafana
// resolves the alerts of a rule it pauses or deletes (grafana_state_reason), a model's Notifications switch stops its alerts,
// and an alert whose resolve never came is found by the watcher (checkGone). The card says the reason, its thread
// has one line, and the timeline one Closed event. The rules themselves (what continues a card, when an alert is gone)
// are in notify/endings.

// testCardAge is how long a test or demo card (tools/card) stays open when nobody resolves it.
const testCardAge = 24 * time.Hour

// activeTimeout bounds the read of what Grafana's Alertmanager has, once per watcher round.
const activeTimeout = 20 * time.Second

// labelNoticed marks the payload of a lost resolve (closeGone) with the time the plugin noticed the recovery, which the
// timeline tells next to the time it happened.
const labelNoticed = "recovery_noticed"

// endGroup closes every open card of the notification's group (each team's, the owner's and the Following copies') for
// the reason, and ends what held its notifications back. A failure to write or draw a card is returned, so Grafana
// sends the notification again and the card is finished then (endCard).
func (n *Notifier) endGroup(ctx context.Context, p card.Payload, why card.Why) error {
	group := card.GroupKey(p)
	if err := n.messages.DropHeld(group); err != nil {
		slog.Warn("Saving the notification held back failed", "error", err)
	}
	var errs []error
	cards := n.messages.Open()
	maps.Copy(cards, n.messages.StaleCards())
	for key, c := range cards {
		_, base := card.SplitTeamGroup(records.GroupOfKey(key))
		if base != group || c.Payload == nil || (c.Resolved && !stuck(c, why)) {
			continue
		}
		if err := n.endCard(ctx, key, why); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// stuck is whether the card was closed for the reason but not drawn yet (a stop or a failed update in between): ending
// it again finishes it.
func stuck(c records.Card, why card.Why) bool {
	return c.Resolved && c.Stale && c.Closed != nil && c.Closed.Why == why
}

// endCard closes one open card for the reason: the record first (closed, stale), then the message drawn again from it,
// then one line in its thread. A Following copy is closed without a line or an event of its own. A card closed for the
// reason already but not drawn is drawn now. It returns the failure to write or draw.
func (n *Notifier) endCard(ctx context.Context, key string, why card.Why) error {
	return n.endCardHeld(ctx, key, why, time.Time{})
}

// endCardHeld is endCard for a close made on a held resolve (held is the hold it read): the card is left as it is when
// its record's hold isn't that one any more, because an alert came and the card went on.
func (n *Notifier) endCardHeld(ctx context.Context, key string, why card.Why, held time.Time) error {
	n.mu.Lock()
	c, ok := n.messages.Get(key)
	if !ok || c.Payload == nil || (c.Resolved && !stuck(c, why)) {
		n.mu.Unlock()
		return nil
	}
	if !c.Resolved && !held.IsZero() && (c.Timeline == nil || !c.Timeline.ResolveHeld.Equal(held)) {
		n.mu.Unlock()
		return nil
	}
	now := time.Now()
	finish := c.Resolved
	copied := isCopyKey(key)
	if !finish {
		ended, err := n.messages.DropRecoveryMutes(records.GroupOfKey(key))
		if err != nil {
			slog.Warn("Saving the end of a mute failed", "error", err)
		}
		n.emitUnmuted(ended, alertevents.Plugin, map[string]any{"recovered": true})
		// The phase stays the last one it had: a card that comes back says what it was
		c.Resolved, c.Closed, c.At, c.Stale = true, &card.Closed{At: now, Why: why}, now, true
		if c.Timeline != nil {
			tl := c.Timeline.Clone()
			tl.Missing, tl.Misses, tl.ResolveHeld, tl.ResolveAlerts = time.Time{}, 0, time.Time{}, nil
			c.Timeline = tl
		}
		if err := n.messages.Put(key, c); err != nil {
			n.mu.Unlock()
			slog.Warn("Closing a card failed", "card", key, "error", err)
			return err
		}
		if !copied {
			e := n.eventFor(key, *c.Payload, alertevents.Closed, now)
			e.Card, e.Team = key, plainTeam(TeamOfKey(key))
			e.Detail = map[string]any{"reason": why.Phrase(), "why": string(why)}
			n.emit(e)
		}
	}
	n.mu.Unlock()
	if err := n.Draw(ctx, key); err != nil {
		slog.Warn("Drawing the closed card failed; it is drawn again", "card", key, "error", err)
		return err
	}
	if copied || finish {
		return nil
	}
	if ch, ok := n.channels[c.Kind].(card.Updater); ok {
		if err := ch.Reply(ctx, c.Ref, []card.ThreadLine{card.EndedLine(n.titleOf(key), why)}, now); err != nil {
			slog.Warn("Posting the closing in the card's thread failed", "error", err)
		}
	}
	return nil
}

// activeAlerts is what Grafana's Alertmanager has of our rules' alerts, silenced and inhibited ones included, read once
// (a watcher round) and matched locally.
type activeAlerts []card.Alert

// has is whether an alert with all the labels is there.
func (a activeAlerts) has(labels map[string]string) bool {
	for _, x := range a {
		match := true
		for k, v := range labels {
			match = match && x.Labels[k] == v
		}
		if match {
			return true
		}
	}
	return false
}

// activeSnapshot is what the watcher read of the Alertmanager for the round in progress (ok false: it couldn't).
type activeSnapshot struct {
	list activeAlerts
	ok   bool
}

// readActive reads our rules' alerts once, with its own timeout. ok is false when they can't be read.
func (n *Notifier) readActive(ctx context.Context) (activeAlerts, bool) {
	read := n.activeNow
	if read == nil {
		read = n.firingNow
	}
	if read == nil {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, activeTimeout)
	defer cancel()
	list, err := read(ctx, map[string]string{})
	if err != nil {
		slog.Warn("Reading what Grafana's Alertmanager has failed; no card is closed as gone this round", "error", err)
		return nil, false
	}
	return list, true
}

// checkGone is the watcher's look at one open card whose alert may be gone. A card whose model has Notifications off is
// closed for that. A test or demo card is closed after testCardAge. A real card whose alert Grafana's Alertmanager (silenced
// alerts count as there) hasn't had in two looks in a row over endings.Grace is a lost resolve: it is closed as the
// recovery it was when its entity is Healthy now, else as gone. It returns true when it closed the card. When the
// Alertmanager can't be read nothing changes.
func (n *Notifier) checkGone(ctx context.Context, key string, c records.Card) bool {
	if c.Resolved || c.Payload == nil {
		return false
	}
	if n.modelOff(*c.Payload) {
		return n.endCard(ctx, key, card.WhyOff) == nil
	}
	lead, _ := c.Payload.Lead()
	if lead.Labels["test"] == "true" || lead.Labels["demo"] != "" {
		since := c.At
		if c.Timeline != nil && !c.Timeline.Since.IsZero() {
			since = c.Timeline.Since
		}
		if time.Since(since) < testCardAge {
			return false
		}
		return n.endCard(ctx, key, card.WhyAged) == nil
	}
	if c.Timeline == nil || !c.Timeline.ResolveHeld.IsZero() {
		return false // (a held resolve has its own end, closeHeld)
	}
	snap := n.snap
	if snap == nil {
		// (outside a watcher round: read now)
		list, ok := n.readActive(ctx)
		snap = &activeSnapshot{list: list, ok: ok}
	}
	if !snap.ok {
		return false
	}
	present := snap.list.has(records.HeldOf(*c.Payload).Labels())
	look, closeNow := endings.Look{First: c.Timeline.Missing, Misses: c.Timeline.Misses}.Next(present, time.Now(), endings.Grace(n.checkEvery()))
	if look.First != c.Timeline.Missing || look.Misses != c.Timeline.Misses {
		n.mu.Lock()
		cur, ok := n.messages.Get(key)
		if ok && !cur.Resolved && cur.Timeline != nil && cur.Same(c.Ref) {
			tl := cur.Timeline.Clone()
			tl.Missing, tl.Misses = look.First, look.Misses
			cur.Timeline = tl
			if err := n.messages.Put(key, cur); err != nil {
				slog.Warn("Saving the card's timeline failed", "error", err)
			}
		}
		n.mu.Unlock()
	}
	if !closeNow {
		return false
	}
	slog.Info("The card's alert is gone from Grafana; closing the card", "card", key)
	return n.closeGone(ctx, key, c, look.First)
}

// closeGone closes a card whose alert has been gone from Grafana without a resolve: a lost resolve. When the entity is
// exactly Healthy in the model now, the card closes as the recovery it was (the resolve it never got, ended when the
// alert was first missed); when it fails, is Unknown or isn't in the graph, as "alert no longer active". When the model
// can't be read the card stays open and the watcher asks again. It returns whether the card was closed.
func (n *Notifier) closeGone(ctx context.Context, key string, c records.Card, missedAt time.Time) bool {
	lead, _ := c.Payload.Lead()
	entity := lead.Labels["entity"]
	if n.pics.Graphs == nil || lead.Labels["model_id"] == "" || entity == "" || lead.Labels["alertname"] == "DatasourceError" {
		return n.endCard(ctx, key, card.WhyGone) == nil
	}
	readCtx, cancel := context.WithTimeout(ctx, graphTimeout)
	defer cancel()
	nodes, _, err := graph.ReadModel(readCtx, n.pics.Graphs, lead.Labels["model_id"])
	if err != nil {
		return false
	}
	healthy := false
	for _, node := range nodes {
		if strings.EqualFold(node.ID, entity) {
			healthy = node.State == "Healthy"
		}
	}
	if !healthy {
		return n.endCard(ctx, key, card.WhyGone) == nil
	}
	// It recovered when its history first says Healthy, not when the alert was missed or the plugin noticed
	endedAt, fromHistory := missedAt, false
	since := c.At
	if c.Timeline != nil && !c.Timeline.Since.IsZero() {
		since = c.Timeline.Since
	}
	now := time.Now()
	// A firing alert's end is zero or a placeholder in the future; one Grafana did set is the recovery's own time
	if ends := lead.EndsAt; ends.IsZero() || ends.After(now) {
		if points, err := graph.ReadEntityHistory(readCtx, n.pics.Graphs, lead.Labels["model_id"], entity, since, now); err == nil {
			if at, ok := graph.RecoveredAt(points, since); ok && at.Before(now) {
				endedAt, fromHistory = at, true
			}
		}
	}
	p := *c.Payload
	p.Status = "resolved"
	p.Alerts = make([]card.Alert, len(c.Payload.Alerts))
	copy(p.Alerts, c.Payload.Alerts)
	for i := range p.Alerts {
		p.Alerts[i].Status = "resolved"
		if fromHistory || p.Alerts[i].EndsAt.IsZero() || p.Alerts[i].EndsAt.After(now) {
			p.Alerts[i].EndsAt = endedAt
		}
		// The timeline says the recovery was noticed late (no resolve came), and when
		labels := map[string]string{}
		maps.Copy(labels, p.Alerts[i].Labels)
		labels[labelNoticed] = now.UTC().Format(time.RFC3339)
		p.Alerts[i].Labels = labels
	}
	img, path := n.imagesOf(ctx, p, true)
	if err := n.send(ctx, p, img, path); err != nil {
		slog.Warn("Closing the card of a lost resolve failed; trying again", "card", key, "error", err)
		return false
	}
	return true
}

// continuesAfterEnd is whether an alert that comes after the card was closed for a reason continues it (endings.Continues):
// the entity's history since the closing has no Healthy stretch. When the history can't be read, within a day.
func (n *Notifier) continuesAfterEnd(ctx context.Context, c records.Card, p card.Payload) bool {
	if c.Closed == nil || c.Closed.Why == "" {
		return false
	}
	now := time.Now()
	return endings.Continues(c.Closed.Why, c.Closed.At, now, n.recoveredSince(ctx, p, c.Closed.At, now))
}

// recoveredSince is whether the alert's entity was Healthy at some time since: nil when the history can't be read.
func (n *Notifier) recoveredSince(ctx context.Context, p card.Payload, since, now time.Time) *bool {
	lead, _ := p.Lead()
	entity := lead.Labels["entity"]
	if n.pics.Graphs == nil || lead.Labels["model_id"] == "" || entity == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, graphTimeout)
	defer cancel()
	states, err := graph.ReadEntityStates(ctx, n.pics.Graphs, lead.Labels["model_id"], entity, since, now)
	if err != nil {
		return nil
	}
	recovered := false
	for _, s := range states {
		recovered = recovered || s == "Healthy"
	}
	return &recovered
}

// readErrorOfGoneDatasource is whether the notification is about a datasource's "can't read" alert and the datasource is
// gone: its rule was removed with it. A resolve then is no recovery (nothing was read again), and a firing one (the
// rule's last evaluation, or Grafana sending it again) opens no card.
func (n *Notifier) readErrorOfGoneDatasource(ctx context.Context, p card.Payload) (firing, gone bool) {
	lead, firing := p.Lead()
	uid := lead.Labels["datasource_uid"]
	return firing, n.datasourceGone != nil && lead.Labels["alertname"] == "DatasourceError" && uid != "" &&
		uid != ids.DatasourceUID && n.datasourceGone(ctx, uid)
}

// EndReadErrorsOfGoneDatasources closes, as "Alert rule removed", the open "can't read" cards of datasources that are not
// in current (the UIDs of the datasources there are). The app calls it every sync round before it removes the rules
// of a datasource that went, so the intent is written first and a stop in between is finished by the next round: Grafana
// resolves a read error whose rule goes like one that recovered (grafana_state_reason MissingSeries), which the card
// would say as "Grafana reads Azure again". A card of the provisioned datasource (no datasource_uid) is never closed here.
func (n *Notifier) EndReadErrorsOfGoneDatasources(ctx context.Context, current []string) error {
	var errs []error
	for key, c := range n.messages.Open() {
		if c.Payload == nil || c.Resolved {
			continue
		}
		lead, _ := c.Payload.Lead()
		if lead.Labels["alertname"] != "DatasourceError" {
			continue
		}
		_, group := card.SplitTeamGroup(records.GroupOfKey(key))
		if uid := card.DatasourceOfGroup(group); uid == "" || slices.Contains(current, uid) {
			continue
		}
		if err := n.endCard(ctx, key, card.WhyRemoved); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
