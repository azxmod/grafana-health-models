package notify

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// updateInPlace is postOrUpdate's branch for a team's card of the group that exists and is to be updated: it is open,
// or resolved and reopened (a read error, or an alert back or flapping). It redraws the card, keeps the new phase,
// tells the timeline and posts the change in the card's thread. handled is false only when the card is gone from the
// channel (card.ErrCardGone): the caller then posts a new one. back, flap, resumed and recovered say what kind of
// return of the alert this is (postOrUpdate decides them); n.mu held.
func (n *Notifier) updateInPlace(ctx context.Context, d dest, ch card.Updater, msg card.Notice, path *card.Path, c records.Card, images *records.Images,
	back bool, endedWhy card.Why, endedAt, recovered time.Time, flap, resumed bool) (handled bool, err error) {
	p := msg.Payload
	key := records.CardKeyOf(d.kind, d.group(p))
	_, firing := p.Lead()
	ph := card.Phase(p)
	lead, _ := p.Lead()
	if staleHeld(ctx, c, key) {
		return true, nil // a held resolve that an alert has overtaken (escalation.go)
	}
	wasCause := ""
	if c.Timeline != nil {
		wasCause = c.Timeline.ErrorCause
	}
	reopened := firing && c.Phase == "resolved" && card.ReadErrorCauseOf(p) != ""
	if flap && !resumed {
		// The same incident, fired again: the card counts it before it is drawn (its badge), pending until its update is done
		tl := c.Timeline.Clone()
		if tl.Flapped++; tl.Flapped == 1 {
			tl.FlapFrom = recovered
		}
		tl.FlapRecovered, tl.FlapPending = recovered, true
		c.Timeline = tl
	}
	if c.Resolved {
		// Reopening: the record first, open and stale, so a stop before the redraw leaves a card the watcher draws
		// again (redrawStale); the phase stays "resolved" until the card is drawn, so the thread still says it
		c.Resolved, c.Closed, c.Stale, c.At, c.Payload = false, nil, true, time.Now(), &p
		if err := n.messages.Put(key, c); err != nil {
			return true, err
		}
	}
	msg.IncidentNumber = n.numberCard(&c, p, reopened && firing, firing && msg.Follow == nil)
	err = n.redraw(ctx, ch, key, &c, msg)
	if err == nil {
		n.noteDeliveryOf(d, p, nil)
		n.noteImage(d, msg)
		now := time.Now()
		var tl *card.Timeline
		if c.Timeline != nil {
			tl = c.Timeline.Clone()
			tl.ResolveHeld, tl.ResolveAlerts = time.Time{}, nil // the alert that came after a held resolve: an escalation (escalation.go)
		} else {
			tl = &card.Timeline{Since: card.OpenedAt(p, now), Ends: pathEnds(path)} // (a card from before the timeline: nothing to catch up)
		}
		// The thread says the path's changes (the cause) first, the card's own state last; one reply for all. A
		// resolved card tells recoveries only: what still fails below it is no news
		stepPath := path
		if !firing && path != nil {
			stepPath = &card.Path{Seen: path.Seen}
		}
		if cause := card.ReadErrorCauseOf(p); cause != "" {
			tl.ErrorCause = cause
		}
		if cause := card.CauseOf(msg); cause != "" {
			tl.Cause = cause
		}
		lines := tl.Step(now, stepPath)
		pathLines := slices.Clone(lines)
		prevPhase := c.Phase
		prevSeverity := severityOf(c.Payload)
		line, at, changed := card.PhaseLine(p, c.Phase, prevSeverity, tl.Since, now)
		release := changed // whether the thread has a state line to say
		switch {
		case flap:
			// The thread tells the first flap only; the card and the timeline tell each
			tl.FlapPending = false
			tl.FlapMuted = tl.FlapMuted || msg.Mute != nil
			line, at, changed = card.FlapLine(lead.Labels["commitment"], max(now.Sub(recovered), 0)), now, tl.Flapped == 1
			release = changed
			if changed {
				lines = append(lines, line)
			}
		case back:
			// One line for the alert coming back, whatever state it comes back in
			line, at, changed = card.BackLine(p, endedWhy), now, true
			release = true
			lines = append(lines, line)
		case changed && !firing && tl.Flapped > 0 && !tl.FlapEnded:
			// A recovery inside a flapping series: the thread tells the end of the series (flapEnd), not each recovery
			release = false
		case changed:
			if reopened {
				line = card.AgainLine(line, wasCause)
			}
			if !firing && c.Timeline != nil && c.Timeline.Number > 0 {
				line.Text += " · #" + strconv.FormatInt(c.Timeline.Number, 10)
			}
			lines = append(lines, line)
		}
		if path != nil {
			tl.Drawn, tl.Redrawn = path.Sig(), now
		}
		var replies []card.Reply
		if msg.Mute != nil {
			tl.Drop()
		} else {
			replies = tl.Release(now, at, lines, release)
		}
		notify := make([][]card.Tag, len(replies))
		for i, r := range replies {
			if msg.Follow == nil && !flap {
				notify[i] = n.mentionFor(d.kind, d.team, modelOf(p), tl, ph, firing, r, now)
			}
		}
		shown := showMentioned(tl, notify) // drawn on the card after the reply
		c.Resolved, c.At, c.Phase, c.Payload, c.Images, c.Stale, c.Timeline = !firing, now, ph, &p, images, shown, tl
		if msg.Follow != nil {
			c.Follow = msg.Follow
		}
		if err := n.messages.Put(key, c); err != nil {
			return true, err
		}
		if back && msg.Follow == nil {
			n.emitBack(key, p, endedWhy, endedAt, now, images.Moment)
		}
		if flap && msg.Follow == nil {
			n.emitFlapping(key, p, now.Sub(recovered), tl.Flapped, images.Moment)
		}
		if reopened && msg.Follow == nil {
			n.emitReadAgain(d, msg, key, c.Ref.Link, images.Moment)
		}
		if msg.Follow == nil {
			n.emitChange(key, p, prevPhase, prevSeverity, ph, changed && !back && !flap, at, tl.Since, pathLines, path.Sig(), now, msg.Mute != nil, images.Moment)
		}
		for i, r := range replies {
			// The card is already up to date, so a failed reply doesn't fail the notification (Grafana would
			// retry it all); the thread just misses that step
			if err := n.sendReply(ctx, d, c.Ref, r, notify[i]); err != nil {
				slog.Warn("Posting the change in the card's thread failed", "error", err)
			}
		}
		if shown {
			if err := n.redraw(ctx, ch, key, &c, msg); err != nil {
				slog.Warn("Drawing the tags a reply mentioned on the card failed", "error", err)
			} else {
				c.Stale = false
				if err := n.messages.Put(key, c); err != nil {
					slog.Warn("Saving the card failed", "error", err)
				}
			}
		}
		return true, nil
	}
	if !errors.Is(err, card.ErrCardGone) {
		n.noteDeliveryOf(d, p, err)
		return true, err
	}
	slog.Warn("The alert card can't be updated; posting a new one", "error", err)
	return false, nil
}
