package notify

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// incidentTimeout is how long the database may take for the incident's start and number.
const incidentTimeout = 3 * time.Second

// incidentOf is the incident a new card of the notification's alert belongs to: the one the open cards of the same alert
// (other teams', other channels') are in, or the resolved card the alert flaps (the cooldown continues its incident),
// else the alert's own fired time. Azure and Grafana raise an alert again with another severity when Degraded becomes
// Unhealthy, so a team first told then joins the incident already open.
func (n *Notifier) incidentOf(p card.Payload, now time.Time) time.Time {
	ctx, cancel := context.WithTimeout(context.Background(), incidentTimeout)
	defer cancel()
	return n.incidentOfWithin(ctx, p, now)
}

func (n *Notifier) incidentOfWithin(ctx context.Context, p card.Payload, now time.Time) time.Time {
	base := card.GroupKey(p)
	var since time.Time
	for key, c := range n.messages.Open() {
		if _, b := card.SplitTeamGroup(records.GroupOfKey(key)); b != base || c.Timeline == nil || c.Timeline.Since.IsZero() {
			continue
		}
		if since.IsZero() || c.Timeline.Since.Before(since) {
			since = c.Timeline.Since
		}
	}
	if since.IsZero() {
		for key, c := range n.messages.Resolved() {
			if _, b := card.SplitTeamGroup(records.GroupOfKey(key)); b != base || c.Timeline == nil || c.Timeline.Since.IsZero() {
				continue
			}
			if _, flaps := n.flaps(c, p, now); flaps && (since.IsZero() || c.Timeline.Since.Before(since)) {
				since = c.Timeline.Since
			}
		}
	}
	if since.IsZero() {
		return n.startOf(ctx, p, now)
	}
	return since
}

// incidentGap is how long between one alert of an entity ending and the next one starting still makes one incident (the
// same gap the alert lists merge by): Azure and Grafana raise the next severity a moment after closing the last.
const incidentGap = 2 * time.Minute // (db.IncidentGap, which the engine's db package keeps for its own numbering)

// startOf is when the incident of an alert no card is open for began: its own start, or the start of the entity's alert
// that ended just before it (one of the notification's, or an incident already numbered whose start lies within the gap),
// so an escalation nobody was told of is the one incident the lists show.
func (n *Notifier) startOf(ctx context.Context, p card.Payload, now time.Time) time.Time {
	// Whole seconds: the incident rows are keyed by them, and the events of the unposted alert and of the card posted later
	// must carry the same time to be one row
	since := card.OpenedAt(p, now).Truncate(time.Second)
	for changed := true; changed; {
		changed = false
		for _, a := range p.Alerts {
			if a.Status != "resolved" || a.EndsAt.IsZero() {
				continue
			}
			if start := card.OpenedAt(card.Payload{Alerts: []card.Alert{a}}, now).Truncate(time.Second); start.Before(since) && !a.EndsAt.Before(since.Add(-incidentGap)) {
				since, changed = start, true
			}
		}
	}
	lead, _ := p.Lead()
	if n.events == nil || lead.Labels["model_id"] == "" || lead.Labels["entity"] == "" {
		return since
	}
	if start, ok, err := n.events.IncidentStartNear(ctx, lead.Labels["model_id"], lead.Labels["entity"], since, incidentGap); err == nil && ok && start.Before(since) {
		since = start
	}
	return since
}

// incidentNumber is the running number of the incident a card of the alert opened (the key: model, entity, time). It is
// asked for before the card is posted, and the same key always gets the same number, so a post that a stop interrupted and
// that is made again has the number it had; the database hands each number out once, whichever instance asks. 0 when
// there is no recorder, the alert has no model, or the number can't be made (the card goes without it).
func (n *Notifier) incidentNumber(p card.Payload, since time.Time) int64 {
	ctx, cancel := context.WithTimeout(context.Background(), incidentTimeout)
	defer cancel()
	return n.incidentNumberWithin(ctx, p, since)
}

func (n *Notifier) incidentNumberWithin(ctx context.Context, p card.Payload, since time.Time) int64 {
	lead, _ := p.Lead()
	if n.events == nil || lead.Labels["model_id"] == "" || lead.Labels["entity"] == "" || lead.Labels["alertname"] == "DatasourceError" || since.IsZero() {
		return 0
	}
	num, err := n.events.IncidentNumber(ctx, lead.Labels["model_id"], lead.Labels["entity"], since)
	if err != nil {
		slog.Warn("The incident's number couldn't be made; the card goes without it", "error", err)
		return 0
	}
	return num
}

// numberFiring gives the incident of a firing notification its number as soon as the app learns of it, before anything
// decides to post nothing (no team receives it, notifications off, filtered, held by a maintenance window or a mute): every incident
// has a number, posted or not. A card posted later asks for the same key and keeps it. A group with an open card that
// has a number is the incident that number is of: nothing to ask. The database calls share one timeout, so a slow
// database delays the webhook once.
func (n *Notifier) numberFiring(p card.Payload) {
	if _, firing := p.Lead(); !firing {
		return
	}
	base := card.GroupKey(p)
	for key, c := range n.messages.Open() {
		if _, b := card.SplitTeamGroup(records.GroupOfKey(key)); b == base && c.Timeline != nil && c.Timeline.Number > 0 {
			return
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), incidentTimeout)
	defer cancel()
	since := n.incidentOfWithin(ctx, p, time.Now())
	if n.incidentNumberWithin(ctx, p, since) > 0 {
		n.emitFired(p, since)
	}
}

// hasOpenCard is whether a card of the alert's group is open: its own events tell the alert's story.
func (n *Notifier) hasOpenCard(p card.Payload) bool {
	base := card.GroupKey(p)
	for key := range n.messages.Open() {
		if _, b := card.SplitTeamGroup(records.GroupOfKey(key)); b == base {
			return true
		}
	}
	return false
}

// emitFired writes the Fired event of an alert no card is open for yet (it may never get one: no team receives it, notifications
// off, filtered, held, muted), so its timeline has its first row: the state, severity and cause, no image. The card
// posted later has the same event with its image, which replaces this one.
func (n *Notifier) emitFired(p card.Payload, since time.Time) {
	lead, _ := p.Lead()
	if n.events == nil || since.IsZero() {
		return
	}
	e := eventOf(p, alertevents.Fired, since)
	e.Fired = since
	e.Key, e.Actor = "fired", sourceActor(p)
	e.Detail = map[string]any{"state": lead.Labels["state"], "severity": lead.Labels["severity"], "cause": card.CauseOf(card.Notice{Payload: p})}
	n.emit(e)
}

// endResolved records the end of the incident of each resolved alert of a notification, as the alert's end time says, for
// the incidents no card was posted for (a card's own events end its incident): an alert that starts within two minutes of
// it is the same incident. The incident is the numbered one the alert is part of (its own start, or the earlier start
// startOf finds); one that was never numbered is left alone.
func (n *Notifier) endResolved(p card.Payload) {
	if n.events == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), incidentTimeout)
	defer cancel()
	now := time.Now()
	for _, a := range p.Alerts {
		model, entity := a.Labels["model_id"], a.Labels["entity"]
		if a.Status != "resolved" || a.EndsAt.IsZero() || model == "" || entity == "" || a.Labels["alertname"] == "DatasourceError" {
			continue
		}
		fired := card.OpenedAt(card.Payload{Alerts: []card.Alert{a}}, now).Truncate(time.Second)
		start, numbered, err := n.events.IncidentStartNear(ctx, model, entity, fired, incidentGap)
		numbered = numbered && err == nil
		if numbered && start.Before(fired) {
			fired = start
		}
		if err := n.events.EndIncident(ctx, model, entity, fired, a.EndsAt); err != nil {
			slog.Warn("The incident's end couldn't be recorded", "error", err)
		}
		// The Recovered row of an incident no card is open for (an open card writes its own when it updates)
		if numbered && !n.hasOpenCard(card.Payload{Alerts: []card.Alert{a}}) {
			e := eventOf(card.Payload{Alerts: []card.Alert{a}}, alertevents.Recovered, a.EndsAt)
			e.Fired = fired
			e.Key, e.Actor, e.Detail = fmt.Sprintf("recovered|%d", a.EndsAt.UnixMilli()), sourceActor(card.Payload{Alerts: []card.Alert{a}}), map[string]any{}
			if a.EndsAt.After(fired) {
				e.Detail["openSeconds"] = int64(a.EndsAt.Sub(fired).Seconds())
			}
			n.emit(e)
		}
	}
}

// numberCard is the number the open card is drawn with. A card from before the numbers, or one that reopened (the next
// failure is another incident: its start is taken again), gets its number first, kept in the card c (a copy of the
// record) for the update that follows; a card with a number keeps it.
func (n *Notifier) numberCard(c *records.Card, p card.Payload, reopened, numbered bool) int64 {
	if c.Timeline == nil {
		return 0
	}
	if (reopened || c.Timeline.Number == 0) && numbered {
		tl := c.Timeline.Clone()
		if reopened {
			tl.Since = card.OpenedAt(p, time.Now())
		}
		tl.Number = n.incidentNumber(p, tl.Since)
		c.Timeline = tl
	}
	return c.Timeline.Number
}
