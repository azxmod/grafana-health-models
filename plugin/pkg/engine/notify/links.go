package notify

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// Resolve a card left open (docs/contributing/design/teams-card.md): each firing bot card carries a signed link (card.Signer) with
// its key and its channel reference, so the Resolve page (features/resolve) can close it, or take it back, also when the
// records were lost. This file draws the link onto the card and keeps what the page changes in the records; what the
// page offers, and who may act, are features/resolve's.

// draw is the notice of a stored card as it is shown: with its Resolve link while it fires, or closed. A resolved
// card has no link: there is nothing left to close.
func (n *Notifier) draw(key string, c records.Card, msg card.Notice) card.Notice {
	msg.Closed = c.Closed
	if c.Timeline != nil {
		msg.Incident, msg.IncidentNumber, msg.Flapped = c.Timeline.Since, c.Timeline.Number, c.Timeline.Flapped
	}
	msg.Mode = n.modeOf(TeamOfKey(key), msg.Payload)
	msg.EmbedImages = n.embedsFor(c.Ref.Kind)
	n.linkOnly(&msg, c.Ref.Kind)
	if isCopyKey(key) {
		// A copy has no Resolve (it closes with the card it copies)
		if msg.Follow == nil {
			msg.Follow = c.Follow
		}
		if msg.Follow == nil {
			msg.Follow = &card.Following{}
		}
		return msg
	}
	if c.Timeline != nil && msg.Notify == nil {
		msg.Notify = c.Timeline.Notified // the card keeps the tags its first post mentioned, also resolved; an update doesn't notify again
	}
	if c.Timeline != nil {
		msg.Cause = c.Timeline.Cause // a resolved card shows the cause it had while it fired
	}
	if _, firing := msg.Payload.Lead(); n.signer != nil && c.Closed == nil && firing {
		msg.Resolve = n.signer.Sign(card.Claims{Key: key, Ref: c.Ref}, linkIssued(c))
	}
	return msg
}

// redraw updates a stored card's message with its notice drawn from the record (draw). When the chat refused the
// card's mention tags and redrew it without them (card.ErrTagsDropped), the card forgets them (Timeline.Notified), so
// no later redraw asks for them again. c is the working copy of the card: its timeline is changed in place.
func (n *Notifier) redraw(ctx context.Context, ch card.Updater, key string, c *records.Card, msg card.Notice) error {
	err := ch.Update(ctx, c.Ref, n.draw(key, *c, msg))
	if !errors.Is(err, card.ErrTagsDropped) {
		return err
	}
	slog.Warn("The chat refused a tag; the card was redrawn without its mentions", "card", key)
	if c.Timeline != nil {
		tl := c.Timeline.Clone()
		tl.Notified = nil
		c.Timeline = tl
	}
	return n.messages.Put(key, *c)
}

// settle ends a new card's first step after its post: the update that adds its Resolve link (the message ID is known
// only once posted). The card is stored stale before it, so a stop in between, or a failed update, is redone by the
// watcher (redrawStale). n.mu held.
func (n *Notifier) settle(ctx context.Context, ch card.Updater, key string, c records.Card, msg card.Notice) error {
	if err := n.redraw(ctx, ch, key, &c, msg); err != nil {
		slog.Warn("Adding Resolve to the new card failed; the watcher tries again", "card", key, "error", err)
		return nil
	}
	c.Stale = false
	return n.messages.Put(key, c)
}

// linkIssued is the time the card's Resolve link's term counts from: the card's last notification, or the watcher's
// last renewal when that is later.
func linkIssued(c records.Card) time.Time {
	if c.Signed.After(c.At) {
		return c.Signed
	}
	return c.At
}

// renewLinks gives the open cards whose Resolve link ends within card.ResolveRenewBefore a new one: the card is stored
// stale with the new issue time and drawn again, so a stop in between is redone by redrawStale. A card whose alert
// stopped notifying (the rule was paused or deleted) is what the link is for, so it must not outlive it. The
// watcher's step.
func (n *Notifier) renewLinks(ctx context.Context) {
	if n.signer == nil {
		return
	}
	now := time.Now()
	for key, c := range n.messages.Open() {
		if ctx.Err() != nil {
			return
		}
		if isCopyKey(key) || c.Closed != nil || c.Payload == nil || now.Sub(linkIssued(c)) < card.ResolveTTL-card.ResolveRenewBefore {
			continue
		}
		c.Signed, c.Stale = now, true
		if err := n.messages.Put(key, c); err != nil {
			slog.Warn("Renewing a card's Resolve link failed", "card", key, "error", err)
			continue
		}
		if err := n.Draw(ctx, key); err != nil {
			slog.Warn("Drawing a card with a new Resolve link failed; the watcher tries again", "card", key, "error", err)
		}
	}
}

// redrawStale draws the cards again whose message differs from their record (a new card still without Resolve, a
// closed one not yet redrawn): the watcher's step, from the stored records alone.
func (n *Notifier) redrawStale(ctx context.Context) {
	for key := range n.messages.StaleCards() {
		if ctx.Err() != nil {
			return
		}
		if err := n.Draw(ctx, key); err != nil {
			slog.Warn("Drawing a card again from its record failed", "card", key, "error", err)
		}
	}
}
