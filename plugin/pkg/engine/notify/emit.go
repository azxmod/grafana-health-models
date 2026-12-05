package notify

import (
	"cmp"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// noteDeliveryOf is noteDelivery with the alert's timeline: a failure is an event (once for the same error), and so is
// the first delivery that works after one.
func (n *Notifier) noteDeliveryOf(d dest, p card.Payload, err error) {
	var failedBefore time.Time
	if d.kind != card.KindEnriched && n.events != nil {
		team := d.team
		if id, copied := card.FollowOf(team); copied {
			team = id
		}
		if last, ok := n.messages.Deliveries(team)[d.kind]; ok && !last.OK {
			failedBefore = last.At
		}
	}
	n.noteDelivery(d, err)
	if err != nil {
		// The pages and the timeline say a short reason (card.Explain); the error as it came stays here
		slog.Warn("Delivering the card failed", "channel", d.kind, "team", d.team, "error", err)
	}
	if d.kind == card.KindEnriched || n.events == nil {
		return
	}
	key := records.CardKeyOf(d.kind, d.group(p))
	switch {
	case err != nil:
		e := n.eventFor(key, p, alertevents.DeliveryFailed, time.Now())
		e.Card, e.Team = key, plainTeam(d.team)
		e.Key = "delivery_failed|" + key + "|" + card.Brief(err)
		e.Detail = map[string]any{"channel": d.kind, "error": card.Brief(err)}
		n.emit(e)
	case !failedBefore.IsZero():
		e := n.eventFor(key, p, alertevents.DeliveredAfterRetry, time.Now())
		e.Card, e.Team = key, plainTeam(d.team)
		e.Key = fmt.Sprintf("delivered|%s|%d", key, failedBefore.UnixMilli())
		e.Detail = map[string]any{"channel": d.kind}
		n.emit(e)
	}
}

// emitPosted tells that the card was posted to the team (how the team got the alert, whom the first post mentioned, and
// the message's link when the channel gave one).
func (n *Notifier) emitPosted(d dest, msg card.Notice, key string, link string) {
	n.emitCardEvent(d, msg, key, link, false)
}

// emitCardEvent is emitPosted's event; updated marks a card that was already there and was updated in place (a read
// error that fires again on its resolved card: detail updated, which the timeline says as "Updated").
func (n *Notifier) emitCardEvent(d dest, msg card.Notice, key string, link string, updated bool) {
	if n.events == nil || d.kind == card.KindEnriched {
		return
	}
	e := n.eventFor(key, msg.Payload, alertevents.Posted, time.Now())
	e.Card, e.Team, e.Key = key, plainTeam(d.team), ""
	e.Detail = map[string]any{"channel": d.kind, "route": n.routeOf(d, msg.Payload)}
	if len(msg.Notify) > 0 {
		// The tags' names, as the card shows them (never their IDs)
		names := make([]string, len(msg.Notify))
		for i, t := range msg.Notify {
			names[i] = t.Name
		}
		e.Detail["mentions"] = names
	}
	if link != "" {
		e.Detail["link"] = link
	}
	if updated {
		e.Detail["updated"] = true
	}
	n.emit(e)
}

// emitChange tells what a notification changed on an open card: it recovered, went between Degraded and Unhealthy, or
// was acknowledged in Azure, and what changed below it (the thread's lines). These are the alert's, not one team's: the
// same change on each team's card is one event.
func (n *Notifier) emitChange(key string, p card.Payload, prev, prevSeverity, cur string, changed bool, at, since time.Time, pathLines []card.ThreadLine, pathSig string, now time.Time, muted bool, image string) {
	if n.events == nil {
		return
	}
	_, firing := p.Lead()
	if changed && prev != "" {
		prevState, prevAzure, _ := strings.Cut(prev, "|")
		state, azure, _ := strings.Cut(cur, "|")
		switch {
		case !firing:
			e := n.eventFor(key, p, alertevents.Recovered, at)
			e.Key, e.Actor = fmt.Sprintf("recovered|%d", at.UnixMilli()), sourceActor(p)
			e.Detail, e.Image = map[string]any{}, image
			if lead, _ := p.Lead(); lead.Labels["alertname"] == "DatasourceError" {
				e.Detail["readsAgain"] = true
			}
			if !since.IsZero() && at.After(since) {
				e.Detail["openSeconds"] = int64(at.Sub(since).Seconds())
			}
			if lead, _ := p.Lead(); lead.Labels[labelNoticed] != "" {
				// A lost resolve: it recovered at `at`, the plugin noticed later
				e.Detail["noticedLate"] = true
				e.Detail["noticedAt"] = lead.Labels[labelNoticed]
			}
			n.emit(e)
		case state != prevState && state != "error": // (a read error reopening is no state change)
			e := n.eventFor(key, p, alertevents.State, at)
			e.Key, e.Actor = fmt.Sprintf("state|%s>%s|%d", prevState, state, since.UnixMilli()), sourceActor(p)
			e.Detail, e.Image = map[string]any{"from": prevState, "to": state}, image
			if lead, _ := p.Lead(); lead.Labels["severity"] != "" {
				e.Detail["fromSeverity"], e.Detail["toSeverity"] = prevSeverity, lead.Labels["severity"]
			}
			n.emit(e)
		case azure != prevAzure && azure == "acknowledged":
			e := n.eventFor(key, p, alertevents.Acknowledged, at)
			e.Key, e.Actor = "acknowledged", alertevents.Azure
			e.Detail = map[string]any{}
			n.emit(e)
		}
	}
	if text := card.ThreadSummary(pathLines); text != "" && !muted {
		e := n.eventFor(key, p, alertevents.Updated, now)
		e.Key = fmt.Sprintf("updated|%s|%d", cmp.Or(pathSig, text), since.UnixMilli())
		e.Detail = map[string]any{"text": text}
		n.emit(e)
	}
}

// emitBack tells that the alert came back on a card that was closed for a reason (nothing recovered in between): the state
// and severity it is in now, and what it had been closed for.
func (n *Notifier) emitBack(key string, p card.Payload, was card.Why, closedAt, at time.Time, image string) {
	if n.events == nil || isCopyKey(key) {
		return
	}
	lead, _ := p.Lead()
	e := n.eventFor(key, p, alertevents.Back, at)
	e.Card, e.Team, e.Actor, e.Image = key, plainTeam(TeamOfKey(key)), sourceActor(p), image
	// One back event per closing (its time), whatever the clock says about when the alert came back
	e.Key = fmt.Sprintf("back|%s|%d", key, closedAt.UnixNano())
	e.Detail = map[string]any{"state": lead.Labels["state"], "severity": lead.Labels["severity"], "after": was.Phrase(), "why": string(was)}
	n.emit(e)
}

// emitFlapping tells that the alert fired again within the cooldown of its card recovering: the incident goes on, and this
// is the count-th time.
func (n *Notifier) emitFlapping(key string, p card.Payload, after time.Duration, count int, image string) {
	if n.events == nil || isCopyKey(key) {
		return
	}
	lead, _ := p.Lead()
	e := n.eventFor(key, p, alertevents.Flapping, time.Now())
	e.Card, e.Team, e.Actor, e.Image = key, plainTeam(TeamOfKey(key)), sourceActor(p), image
	e.Key = fmt.Sprintf("flapping|%d|%d", count, e.Fired.UnixMilli())
	e.Detail = map[string]any{"afterSeconds": int64(max(after, 0).Seconds()), "count": count, "state": lead.Labels["state"], "severity": lead.Labels["severity"]}
	n.emit(e)
}

// emitHeld tells that a mute or a maintenance window held the team's notification back, and which.
func (n *Notifier) emitHeld(group string, p card.Payload, window *records.Mute) {
	if n.events == nil {
		return
	}
	m, ok := n.messages.MuteOf(group, time.Now())
	by := map[string]any{"by": "mute"}
	switch {
	case ok:
		by["until"], by["reason"], by["actor"] = m.Until, m.Reason, m.By
	case window != nil:
		by["by"], by["name"], by["until"], by["reason"] = "maintenance", window.Name, window.Until, window.Reason
	default:
		return
	}
	team, _ := card.SplitTeamGroup(group)
	e := eventOf(p, alertevents.Held, time.Now())
	e.Team, e.Key = plainTeam(team), fmt.Sprintf("held|%s|%v|%v", group, by["by"], by["until"])
	e.Detail = by
	n.emit(e)
}

// severityOf is the severity of a card's lead alert, empty for a payload not kept.
func severityOf(p *card.Payload) string {
	if p == nil {
		return ""
	}
	lead, _ := p.Lead()
	return lead.Labels["severity"]
}

// emitUnmuted tells that "until it recovers" mutes ended with their alert (it recovered, was resolved manually or was
// closed): one Unmuted event per alert whichever group's mute it was, with the detail on top of who set the mute.
func (n *Notifier) emitUnmuted(ended map[string]records.Mute, actor string, detail map[string]any) {
	for group, m := range ended {
		d := map[string]any{"mutedBy": m.By}
		for k, v := range detail {
			d[k] = v
		}
		n.EmitGroup(group, alertevents.Unmuted, fmt.Sprintf("unmuted|%d", m.At.UnixMilli()), actor, d)
	}
}

// emitReadAgain tells that a read error fired again on its resolved card: the card opens a new incident (the card's
// Since is renewed), whose events start here as a first post's do: Fired once, and for the team's card, which is updated
// in place and not posted again, an event that says so (emitCardEvent). They are told after the reopened record is kept
// (the caller's Put), so a stop between that Put and these emits loses the rows of that outage and never duplicates them:
// the retry finds the card open, and an open card tells no reopening.
func (n *Notifier) emitReadAgain(d dest, msg card.Notice, key, link, image string) {
	e := n.eventFor(key, msg.Payload, alertevents.Fired, time.Now())
	e.Key, e.Actor = "fired", sourceActor(msg.Payload)
	e.Detail, e.Image = map[string]any{"readError": card.ReadErrorCauseOf(msg.Payload)}, image
	n.emit(e)
	n.emitCardEvent(d, msg, key, link, true)
}
