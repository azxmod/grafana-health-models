package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// otherRuleStillFires is whether the notification is the resolve of an alert whose entity another of the app's rules still
// fires: a model's route moved to another datasource (a datasource came, or went), so the old rule's alert resolves
// (MissingSeries) while the new owner's rule raises it. The resolve is no recovery, so it is dropped and the card
// goes on; the new rule's alert (before or after) updates the same card, which is keyed by model and entity. A read
// that fails is no answer: the resolve takes its way.
func (n *Notifier) otherRuleStillFires(ctx context.Context, p card.Payload) bool {
	lead, firing := p.Lead()
	model, entity := lead.Labels["model_id"], lead.Labels["entity"]
	if firing || n.firingNow == nil || model == "" || entity == "" || lead.Labels["alertname"] == "DatasourceError" ||
		lead.Labels["test"] == "true" || lead.Labels["demo"] != "" {
		return false
	}
	still, err := n.firingNow(ctx, map[string]string{"model_id": model, "entity": entity})
	return err == nil && len(still) > 0
}

// holdOf is what holds a team's group (card.TeamGroup) of the notification back right now: its mute, else
// maintenance. No side effects, unlike activeMute (it ends an "until it recovers" mute on a resolve). It may read the
// model's graph: not under n.mu.
func (n *Notifier) holdOf(ctx context.Context, group string, p card.Payload) *records.Mute {
	if m, ok := n.messages.MuteOf(group, time.Now()); ok {
		return &m
	}
	return n.windowHold(ctx, p, time.Now())
}

// windowHold is the maintenance window holding the notification back (WindowScope); nil without windows. Not
// under n.mu.
func (n *Notifier) windowHold(ctx context.Context, p card.Payload, now time.Time) *records.Mute {
	if n.windows == nil {
		return nil
	}
	return n.windows.Hold(ctx, p, now)
}

// activeHold is holdOf for a notification arriving, with the window read beforehand (windowHold, outside n.mu); the
// mute is checked with activeMute (n.mu held).
func (n *Notifier) activeHold(group string, p card.Payload, window *records.Mute) *records.Mute {
	if m := n.activeMute(group, p); m != nil {
		return m
	}
	return window
}

// ReleaseHeld posts what mutes and windows held back that nothing holds back any more, as far as it still fires now
// (stillFiring: Grafana's Alertmanager), to the team it was held back for; what resolved meanwhile is forgotten. A
// held group stays in the store until it's posted, so a stop in between posts it on the next start (a channel that
// updates its cards then finds the card posted and updates it). A group being released by another call is skipped.
func (n *Notifier) ReleaseHeld(ctx context.Context) {
	if n.Off() {
		return
	}
	for _, group := range slices.Sorted(maps.Keys(n.messages.AllHeld())) {
		h, ok := n.messages.AllHeld()[group]
		if !ok || n.holdOf(ctx, group, h.Probe()) != nil {
			continue
		}
		if _, busy := n.releasing.LoadOrStore(group, true); busy {
			continue
		}
		// Claimed: still held as seen? Another call may have posted it and something new been held since
		if cur, ok := n.messages.AllHeld()[group]; !ok || !cur.At.Equal(h.At) {
			n.releasing.Delete(group)
			continue
		}
		p, firing, err := n.stillFiring(ctx, h)
		if err != nil {
			slog.Warn("Reading what still fires of a held notification failed; trying again on the next check", "group", group, "error", err)
			n.releasing.Delete(group)
			continue
		}
		if firing {
			team, _ := card.SplitTeamGroup(group)
			n.postHeld(ctx, p, team)
		}
		if err := n.messages.ReleasedHeld(group, h); err != nil {
			slog.Warn("Saving the end of a hold failed", "error", err)
		}
		n.releasing.Delete(group)
	}
}

// activeMute is the team group's mute for a notification (n.mu held, so the mute resource can't change it between
// the check and the post). "Until it recovers" ends when the notification resolves the card; nil when the group
// isn't muted.
func (n *Notifier) activeMute(group string, p card.Payload) *records.Mute {
	m, ok := n.messages.MuteOf(group, time.Now())
	if !ok {
		return nil
	}
	if lead, firing := p.Lead(); !firing && m.Until.IsZero() {
		if n.cooldown > 0 && lead.Labels["alertname"] != "DatasourceError" {
			// The alert may fire again within the cooldown: the mute lasts until the flapping is over (the mute's own
			// watcher step ends it once the card has stayed resolved), so a team that muted gets no flap lines
			return nil
		}
		if err := n.messages.ResolveMute(group, m); err != nil {
			slog.Warn("Saving the end of a mute failed", "error", err)
		}
		n.emitUnmuted(map[string]records.Mute{group: m}, alertevents.Plugin, map[string]any{"recovered": true})
		return nil
	}
	return &m
}

// drawn is whether a notification will be drawn on any card: not when every destination is muted or in maintenance
// and has no card open to update, so its images needn't be rendered (it's held back, and rendered afresh if it's
// posted when the hold ends).
func (n *Notifier) drawn(ctx context.Context, p card.Payload) bool {
	window := n.windowHold(ctx, p, time.Now())
	_, firing := p.Lead()
	for _, d := range n.destinations(p, nil) {
		group := d.group(p)
		m := window
		if mute, ok := n.messages.MuteOf(group, time.Now()); ok {
			m = &mute
		}
		if m == nil || (!firing && m.Until.IsZero()) {
			return true
		}
		if _, updates := n.channels[d.kind].(card.Updater); updates {
			if c, ok := n.messages.Get(records.CardKeyOf(d.kind, group)); ok && !c.Resolved {
				return true
			}
		}
	}
	return false
}

// postHeld posts a notification held back by a mute or a maintenance window to the team's cards, with its images.
func (n *Notifier) postHeld(ctx context.Context, p card.Payload, team string) {
	img, path := n.imagesOf(ctx, p, true)
	if err := n.sendTo(ctx, p, img, path, &team); err != nil {
		slog.Warn("Posting the alert held back failed", "error", err)
	}
	e := eventOf(p, alertevents.Released, time.Now())
	e.Team, e.Key = plainTeam(team), fmt.Sprintf("released|%s|%d", team, time.Now().Truncate(time.Minute).Unix())
	e.Detail = map[string]any{}
	n.emit(e)
}

// Redraw updates a team group's cards (card.TeamGroup) in each channel that updates them, with their last
// notification and images and the group's current mute. A card that's gone is left alone (the next notification
// posts a new one); a card stored without its images (before they were kept) isn't redrawn, so it doesn't lose its
// graph: it shows the mute on its next update.
func (n *Notifier) Redraw(ctx context.Context, group string) error {
	// What holds each card is read before the lock (maintenance reads the model's graph)
	cards := n.messages.CardsOf(group)
	holds := map[string]*records.Mute{}
	for key, c := range cards {
		if c.Payload != nil {
			holds[key] = n.holdOf(ctx, group, *c.Payload)
		}
	}
	team, _ := card.SplitTeamGroup(group)
	n.mu.Lock()
	defer n.mu.Unlock()
	var errs []error
	for key, c := range cards {
		ch, ok := n.channels[c.Kind].(card.Updater)
		if !ok || c.Payload == nil {
			continue
		}
		m := holds[key] // the mute, or the maintenance holding the card
		if c.Images == nil {
			slog.Info("Not redrawing a card stored without its images; it shows the mute on its next update", "card", key)
			continue
		}
		img := n.pics.Restore(c.Images)
		err := n.redraw(ctx, ch, key, &c, card.Notice{Payload: *c.Payload, Team: team, Image: img, Mute: m.OnCard()})
		switch {
		case errors.Is(err, card.ErrCardGone):
			slog.Warn("A muted card can't be updated any more", "card", key, "error", err)
		case err != nil:
			errs = append(errs, fmt.Errorf("%s: %w", c.Kind, err))
		}
	}
	return errors.Join(errs...)
}
