package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// send hands the notification to every destination (routes.go: each team's card in each of its channels): one that
// updates cards keeps it per team's group (postOrUpdate), one that can't posts a new one each time, unless the team's
// card is muted (features/mute) or a window holds it: then a notification no open card shows is held back for that
// team. A failed destination doesn't keep the others from posting. n.mu keeps the mute from changing between its
// check and the posts.
func (n *Notifier) send(ctx context.Context, p card.Payload, img card.GraphImage, path *card.Path) error {
	return n.sendTo(ctx, p, img, path, nil)
}

// sendTo is send to the destinations of one team only (only not nil: a held notification released for it).
func (n *Notifier) sendTo(ctx context.Context, p card.Payload, img card.GraphImage, path *card.Path, only *string) error {
	// The maintenance windows are read before the lock: the model's graph comes from the datasource, which may be slow
	window := n.windowHold(ctx, p, time.Now())
	p = n.withOwner(p)
	n.warmCommitment(ctx, p)
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.pics.Blobs != nil {
		n.once = &onceBlobs{Blobs: n.pics.Blobs, ids: map[[32]byte]string{}}
		defer func() { n.once = nil }()
	}
	var errs []error
	heldBack := map[string]bool{}
	for _, d := range n.destinations(p, only) {
		group := d.group(p)
		m := n.activeHold(group, p, window)
		msg := card.Notice{Payload: p, Team: d.team, Image: img, Mute: m.OnCard(), Space: d.space}
		msg.Mode = n.modeOf(d.team, p)
		msg.EmbedImages = n.embedsFor(d.kind)
		n.linkOnly(&msg, d.kind)
		if _, copied := card.FollowOf(d.team); copied {
			msg.Follow = &card.Following{}
		}
		if _, firing := p.Lead(); n.signer != nil && firing && msg.Follow == nil {
			key := records.CardKeyOf(d.kind, group)
			msg.SignResolve = func(ref card.Ref) string {
				return n.signer.Sign(card.Claims{Key: key, Ref: ref}, time.Now())
			}
		}
		var err error
		held := false
		if u, ok := n.channels[d.kind].(card.Updater); ok {
			held, err = n.postOrUpdate(ctx, d, u, msg, path)
		} else if m == nil && d.post {
			err = n.postOnly(ctx, d, msg)
		} else {
			held = m != nil && d.post
		}
		if held {
			heldBack[group] = true
		}
		if err != nil {
			slog.Error("Posting the alert card failed", "channel", d.kind, "team", d.team, "error", err)
			errs = append(errs, fmt.Errorf("%s: %w", d.kind, err))
		}
	}
	for group := range heldBack {
		if err := n.messages.Hold(group, p); err != nil {
			slog.Warn("Saving the notification held back by a mute failed", "error", err)
		}
		n.emitHeld(group, p, window)
	}
	return errors.Join(errs...)
}

// closeWhileOff applies a resolve to the group's open cards while Notifications are off (the model's alerts stop, or the
// app's rules are paused): each is closed as "notifications turned off" (endGroup), not as recovered. It also ends an
// "until it recovers" mute and drops what a mute held back, so a closed incident isn't posted later. A firing
// notification is dropped.
func (n *Notifier) closeWhileOff(ctx context.Context, p card.Payload) error {
	if _, firing := p.Lead(); firing {
		slog.Info("Notifications are off; not posting", "group", card.GroupKey(p))
		return nil
	}
	slog.Info("Notifications are off; closing the group's open cards", "group", card.GroupKey(p))
	return n.endGroup(ctx, p, card.WhyOff)
}

// pathEnds are the failing ends of a path, nil without one.
func pathEnds(p *card.Path) map[string]card.End {
	if p == nil {
		return nil
	}
	return p.Ends
}

// postOnly posts a new card through a channel that can't update it (a team's Workflow link), and remembers the
// team's last card of the group, so its Mute link finds the commitment (features/mute). The watcher leaves such cards
// alone.
func (n *Notifier) postOnly(ctx context.Context, d dest, msg card.Notice) error {
	_, firing := msg.Payload.Lead()
	p := msg.Payload
	key := records.CardKeyOf(d.kind, d.group(p))
	// The intent first: a stop after the post, before its reference is kept, is known on the next start
	if err := n.messages.Intend(key, card.Phase(p)); err != nil {
		return fmt.Errorf("saving the post's intent: %w", err)
	}
	msg.Incident = n.incidentOf(p, time.Now())
	msg.IncidentNumber = n.incidentNumber(p, msg.Incident)
	ref, err := n.channels[d.kind].Post(ctx, d.target, msg)
	if errors.Is(err, card.ErrNothingToSend) {
		n.messages.Unintend(key)
		return nil
	}
	if err != nil {
		n.messages.Unintend(key)
		n.noteDeliveryOf(d, p, err)
		return err
	}
	n.noteDeliveryOf(d, p, nil)
	n.noteImage(d, msg)
	// The timeline holds the incident (its start and number): the next alert of the card joins it (incidentOf) instead of
	// opening another, as with a channel that updates the card. The watcher leaves the card alone (it can't redraw it).
	if err := n.messages.Put(key, records.Card{Ref: ref, Resolved: !firing, At: time.Now(),
		Phase: card.Phase(p), Payload: &p, Timeline: &card.Timeline{Since: msg.Incident, Number: msg.IncidentNumber}}); err != nil {
		slog.Warn("Saving the posted card failed", "error", err)
		return nil // no record, no event: the timeline tells what the records keep
	}
	n.emitPosted(d, msg, key, ref.Link)
	return nil
}

// postOrUpdate updates the team's card of the group in the channel of that kind while it's open (not yet resolved),
// else posts a new one to the team's target. A card that can't be updated any more (deleted, or the bot removed from
// the team) gets a new post. When an open card's phase changes (Degraded to Unhealthy, acknowledged, recovered), the
// change is also posted in its thread as one line: the card shows the current state, the thread how it got there.
// The new phase is kept before the line is posted, so a stop in between loses the line rather than posting it twice.
// A new card is posted after its intent is kept (intend), and keeps the payload and its timeline
// (card.Timeline) for the watcher (watch.go). A muted card (msg.Mute) gets no new card and no thread line (held: the notification was
// held back); its open card is still updated. A destination that only updates (d.post false) posts nothing. n.mu
// held (send).
func (n *Notifier) postOrUpdate(ctx context.Context, d dest, ch card.Updater, msg card.Notice, path *card.Path) (held bool, err error) {
	p := msg.Payload
	key := records.CardKeyOf(d.kind, d.group(p))
	_, firing := p.Lead()
	ph := card.Phase(p)
	images := n.storeImages(msg.Image, n.embedsFor(d.kind))
	// A card closed for a reason (its rule paused or removed, Notifications off, its alert gone) takes the entity's next
	// alert as the same incident when nothing recovered in between: the same card, thread and incident number
	c, found := n.messages.Get(key)
	endedWhy, endedAt := card.Why(""), time.Time{}
	if found && c.Resolved && c.Closed != nil {
		endedWhy, endedAt = c.Closed.Why, c.Closed.At
	}
	lead, _ := p.Lead()
	back := firing && endedWhy != "" && lead.Labels["alertname"] != "DatasourceError" && n.continuesAfterEnd(ctx, c, p)
	// An alert that fires again within the cooldown of its card recovering is a flap of the same incident. A flap whose
	// update was interrupted (the record is open with FlapPending) is decided from the record, so a retry finishes it
	// as the flap it was, with its line, its event and no mention
	recovered, flap, resumed := time.Time{}, false, false
	if found && !back {
		if firing && !c.Resolved && c.Timeline != nil && c.Timeline.FlapPending {
			recovered, flap, resumed = c.Timeline.FlapRecovered, true, true
		} else {
			recovered, flap = n.flaps(c, p, time.Now())
		}
	}
	if found && !flap && c.Resolved && c.Closed == nil && c.Timeline != nil && c.Timeline.Flapped > 0 && !c.Timeline.FlapEnded {
		// Past the cooldown before the watcher said how it ended: say it now, then this is a new incident
		n.endFlapHeld(ctx, key, c)
	}
	if found && (!c.Resolved || reopens(c, p, time.Now()) || back || flap) {
		if handled, err := n.updateInPlace(ctx, d, ch, msg, path, c, images, back, endedWhy, endedAt, recovered, flap, resumed); handled {
			return false, err
		}
	}
	if c, ok := n.messages.Get(key); ok && c.Closed != nil && !firing {
		// Grafana's resolve of an alert someone closed with Resolve (its page reads firedAlerts, which drops the alert
		// before the rule's resolve is sent): the card is closed already, so nothing is posted
		slog.Info("The card was closed with Resolve; not posting its resolve", "channel", d.kind, "group", d.group(p))
		return false, nil
	}
	if !d.post {
		return false, nil
	}
	if msg.Mute != nil {
		slog.Info("The commitment is muted; no new card", "channel", d.kind, "group", d.group(p))
		return true, nil
	}
	// The tags the team mentions for the card's state go in the first post (a Following copy and a recovered card
	// mention no one)
	var told []string
	if _, ok := ch.(card.Mentioner); ok && firing && msg.Follow == nil && (d.kind == card.KindTeams || d.kind == card.KindSlack) {
		msg.Notify, told = card.Due(n.mentionsOf(d.team, d.kind, modelOf(p)), card.StateOf(ph), nil)
	}
	// The intent first: a stop after the post, before its reference is kept, is known on the next start
	if err := n.messages.Intend(key, ph); err != nil {
		return false, fmt.Errorf("saving the post's intent: %w", err)
	}
	// A card posted while other teams' cards of the alert are open (a re-fire with another severity) joins their incident
	since := n.incidentOf(p, time.Now())
	msg.Incident = since
	number := n.incidentNumber(p, since)
	msg.IncidentNumber = number
	ref, err := ch.Post(ctx, d.target, msg)
	if errors.Is(err, card.ErrNothingToSend) {
		n.messages.Unintend(key)
		return false, nil
	}
	if err != nil {
		n.messages.Unintend(key)
		n.noteDeliveryOf(d, p, err)
		return false, err
	}
	n.noteDeliveryOf(d, p, nil)
	n.noteImage(d, msg)
	switch {
	case ref.Dropped != "":
		slog.Warn("The chat refused a mention; the card went without", "team", d.team, "reason", ref.Dropped)
		n.noteDropped(d, ref.Dropped)
		msg.Notify = nil
	case len(msg.Notify) > 0:
		n.noteMentioned(d)
	}
	// The message ID is known only now, so the card gets its Resolve link in a second step (settle): stored stale first
	posted := records.Card{Ref: ref, Resolved: !firing, At: time.Now(), Phase: ph, Payload: &p, Images: images,
		Timeline: &card.Timeline{Since: since, Number: number, Ends: pathEnds(path), Drawn: path.Sig(), Redrawn: time.Now(),
			ErrorCause: card.ReadErrorCauseOf(p), Cause: card.CauseOf(msg), Told: told, Notified: msg.Notify, MentionedAt: mentionedAt(msg.Notify), MentionedState: mentionedState(msg.Notify, ph)},
		Stale: n.signer != nil && firing && msg.Follow == nil, Follow: msg.Follow}
	if err := n.messages.Put(key, posted); err != nil {
		return false, err
	}
	if firing && msg.Follow == nil {
		e := n.eventFor(key, p, alertevents.Fired, since)
		e.Key, e.Actor = "fired", sourceActor(p)
		lead, _ := p.Lead()
		e.Detail = map[string]any{"state": lead.Labels["state"], "severity": lead.Labels["severity"], "cause": card.CauseOf(msg)}
		if cause := card.ReadErrorCauseOf(p); cause != "" {
			e.Detail["readError"] = cause
		}
		e.Image = posted.Images.Moment
		n.emit(e)
	}
	n.emitPosted(d, msg, key, ref.Link)
	if posted.Stale {
		return false, n.settle(ctx, ch, key, posted, msg)
	}
	return false, nil
}
