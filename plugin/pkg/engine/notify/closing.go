package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// manualPrefix is how a reason may start that only repeats what the timeline and the card say anyway.
var manualPrefix = regexp.MustCompile(`(?i)^\s*resolved manually\s*[:\-–]?\s*`)

// plainReason is the reason as the person meant it: without a leading "Resolved manually" (the form's own words, which
// the timeline, the Handle box and the thread already say), so it is never said twice.
func plainReason(reason string) string {
	return strings.TrimSpace(manualPrefix.ReplaceAllString(reason, ""))
}

// What the Resolve page (features/resolve) calls: the card's link and who may act on it (Draw, VerifyResolve,
// InOwnersChannel, CardInfo), and what the page changes in the records: Close, Reconnect.

// Draw draws one stored card again from its record (its payload, images, mute and Resolve link, or closed), and
// clears its stale mark. A card that is gone is left alone (cleared). Not under Lock: it takes it.
func (n *Notifier) Draw(ctx context.Context, key string) error {
	c, ok := n.messages.Get(key)
	ch, updates := n.channels[c.Kind].(card.Updater)
	if !ok || !updates || c.Payload == nil {
		return nil
	}
	group := records.GroupOfKey(key)
	team, _ := card.SplitTeamGroup(group)
	m := n.holdOf(ctx, group, *c.Payload) // before the lock: maintenance reads the model's graph
	n.mu.Lock()
	defer n.mu.Unlock()
	cur, ok := n.messages.Get(key)
	if !ok || !cur.Same(c.Ref) {
		return nil
	}
	img := n.pics.Restore(cur.Images)
	err := n.redraw(ctx, ch, key, &cur, card.Notice{Payload: *cur.Payload, Team: team, Image: img, Mute: m.OnCard()})
	if err != nil && !errors.Is(err, card.ErrCardGone) {
		return err
	}
	cur.Stale = false
	return n.messages.Put(key, cur)
}

// Lock takes the notifier's lock, as a notification and the watcher do, and returns what releases it: the Resolve
// page checks what fires and changes the records under it, so a notification can't land in between. Draw takes the lock
// itself, so it is called after the release.
func (n *Notifier) Lock() (unlock func()) {
	n.mu.Lock()
	return n.mu.Unlock
}

// VerifyResolve is the claims of a Resolve link's token; card.ErrToken or card.ErrSignature when it isn't ours.
func (n *Notifier) VerifyResolve(token string) (card.Claims, error) { return n.signer.Verify(token) }

// TeamOfKey is the Grafana team a card key is of.
func TeamOfKey(key string) string {
	_, group, _ := strings.Cut(key, "|")
	team, _ := card.SplitTeamGroup(group)
	return team
}

// InOwnersChannel is whether the card's message is in a channel its team owns now (the channel can say where a
// message is, card.Locator; one that can't is believed).
func (n *Notifier) InOwnersChannel(c card.Claims) bool {
	team := TeamOfKey(c.Key)
	if team == "" {
		return true
	}
	loc, ok := n.channels[c.Ref.Kind].(card.Locator)
	if !ok {
		return true
	}
	for _, t := range n.operations().Teams {
		if t.ID == team {
			return n.inChannelsOf(t, loc, c.Ref)
		}
	}
	return false
}

// inChannelsOf is whether the message is in the team's channel of its kind, or in one its subscriptions name.
func (n *Notifier) inChannelsOf(t Team, loc card.Locator, ref card.Ref) bool {
	if target := t.Targets[ref.Kind]; target != "" && loc.InTarget(ref, target) {
		return true
	}
	if ch := n.operations().Channels; ch != nil && ref.Kind == card.KindTeams {
		for _, c := range ch(t.ID) {
			if loc.InTarget(ref, c) {
				return true
			}
		}
	}
	return false
}

// RefOfLink is the reference of the card a message link of a chat points at: the first channel that can read it
// (card.Linker) and finds it a link of its own; the error is the first channel's, which says why it isn't one.
func (n *Notifier) RefOfLink(link string) (card.Ref, error) {
	var first error
	for _, kind := range slices.Sorted(maps.Keys(n.channels)) {
		l, ok := n.channels[kind].(card.Linker)
		if !ok {
			continue
		}
		ref, err := l.ParseLink(link)
		if err == nil {
			return ref, nil
		}
		if first == nil {
			first = err
		}
	}
	if first == nil {
		first = errors.New("no chat channel is set up that reads message links")
	}
	return card.Ref{}, first
}

// CardKeyOf is the key of the record of the message, if the plugin has one.
func (n *Notifier) CardKeyOf(ref card.Ref) (key string, ok bool) { return n.messages.KeyOf(ref) }

// OwnerTeams are the teams whose channel the message is in (card.Locator), by ID.
func (n *Notifier) OwnerTeams(ref card.Ref) []string {
	loc, ok := n.channels[ref.Kind].(card.Locator)
	if !ok {
		return nil
	}
	var out []string
	for _, t := range n.operations().Teams {
		if n.inChannelsOf(t, loc, ref) {
			out = append(out, t.ID)
		}
	}
	return out
}

// CardInfo is what the records say about the card of a Resolve link.
type CardInfo struct {
	// Stamp is what makes the record the same record: compare two reads to see that it did not change in between
	Stamp Stamp
	// Found: the group has a record at all. Same: it is of this message; Open: it is not resolved
	Found, Same, Open bool
	// Lead is the record's lead alert (labels only); URL Grafana's address its last card's links used ("" when unknown)
	Lead card.Alert
	URL  string
}

// Stamp identifies a state of the group's record: which message, whether resolved or closed, and when it was last written.
type Stamp struct {
	Found, Same, Open, Closed bool
	At                        time.Time
}

// CardInfo reads the records for the link's claims.
func (n *Notifier) CardInfo(c card.Claims) CardInfo {
	var i CardInfo
	rec, ok := n.messages.Get(c.Key)
	if !ok {
		return i
	}
	i.Found, i.Same, i.Open = true, rec.Ref.Same(c.Ref), !rec.Resolved
	i.Stamp = Stamp{Found: true, Same: i.Same, Open: i.Open, Closed: rec.Closed != nil, At: rec.At}
	if rec.Payload != nil {
		i.Lead, _ = rec.Payload.Lead()
		i.URL = rec.Payload.ExternalURL
	}
	return i
}

// KnownURL is Grafana's address the group's cards link to: the last one a card of the group used, else the app's.
func (n *Notifier) KnownURL(c card.Claims) string {
	if u := n.CardInfo(c).URL; u != "" {
		return u
	}
	return n.GrafanaURL()
}

// GrafanaURL is the address the app calls Grafana at ("" without the service account).
func (n *Notifier) GrafanaURL() string {
	return n.baseURL
}

// Close closes the card of a Resolve link, whose alert has stopped, in the records: with a record of the message it is
// stored resolved, closed and stale (Draw then redraws it, ReplyClosed says so in its thread), and the watcher
// leaves it. Without one the message is replaced at once by a short card that says why: replaced is whether the group
// has a newer card instead. recorded says which of the two happened. It also ends the "until it recovers" mute of the
// link's group (and its Following copies') with what it held, whichever card the mute is on: Resolve is offered only
// while nothing fires, so a newer card of the group has nothing a mute should still hold back. Under Lock.
func (n *Notifier) Close(ctx context.Context, c card.Claims, by string, replaced bool) (recorded bool, err error) {
	return n.closeWith(ctx, c, by, replaced, "")
}

// CloseWithReason is Close for a card resolved from the app, with the reason the person gave (optional): the card shows
// it and ReplyResolved puts it in the thread.
func (n *Notifier) CloseWithReason(ctx context.Context, c card.Claims, by, reason string) (recorded bool, err error) {
	return n.closeWith(ctx, c, by, false, reason)
}

func (n *Notifier) closeWith(ctx context.Context, c card.Claims, by string, replaced bool, reason string) (recorded bool, err error) {
	ch, ok := n.channels[c.Ref.Kind].(card.Updater)
	if !ok {
		return false, fmt.Errorf("the %s channel can't update cards", c.Ref.Kind)
	}
	now := time.Now()
	reason = plainReason(reason)
	// The incident is closed: an "until it recovers" mute has nothing left to wait for, with a record or without
	ended, err := n.messages.DropRecoveryMutes(records.GroupOfKey(c.Key))
	if err != nil {
		slog.Warn("Saving the end of a mute failed", "error", err)
	}
	n.emitUnmuted(ended, by, map[string]any{"resolved": true})
	rec, has := n.messages.Get(c.Key)
	if !has || !rec.Ref.Same(c.Ref) || rec.Payload == nil {
		err := ch.Update(ctx, c.Ref, card.Notice{Closed: &card.Closed{By: by, At: now, NoRecord: !replaced, Replaced: replaced}})
		if errors.Is(err, card.ErrCardGone) {
			return false, fmt.Errorf("the message is gone from the channel: %w", err)
		}
		return false, err
	}
	// The record first (stale), then the message, then the thread: a stop in between draws it again from the record
	rec.Resolved, rec.Closed, rec.Phase, rec.At, rec.Stale = true, &card.Closed{By: by, At: now, Reason: reason}, "resolved", now, true
	if err := n.messages.Put(c.Key, rec); err != nil {
		return true, err
	}
	e := n.eventFor(c.Key, *rec.Payload, alertevents.Resolved, now)
	e.Card, e.Key, e.Actor = c.Key, "resolved", by
	e.Detail = map[string]any{"reason": reason}
	n.emit(e)
	// The card's copies close with it (a copy has no Resolve of its own)
	n.closeCopies(c.Key, by, reason, now)
	return true, nil
}

// titleOf is the card's entity, as its thread lines name it ("" when the record is gone).
func (n *Notifier) titleOf(key string) string {
	if c, ok := n.messages.Get(key); ok && c.Payload != nil {
		lead, _ := c.Payload.Lead()
		return lead.Labels["commitment"]
	}
	return ""
}

// ReplyClosed says in the card's thread who closed it.
func (n *Notifier) ReplyClosed(ctx context.Context, c card.Claims, by string) {
	ch, ok := n.channels[c.Ref.Kind].(card.Updater)
	if !ok {
		return
	}
	if err := ch.Reply(ctx, c.Ref, []card.ThreadLine{card.ClosedLine(n.titleOf(c.Key), by)}, time.Now()); err != nil {
		slog.Warn("Posting the closing in the card's thread failed", "error", err)
	}
}

// ReplyResolved says in the card's thread who resolved it from the app, and why.
func (n *Notifier) ReplyResolved(ctx context.Context, c card.Claims, by, reason string) {
	ch, ok := n.channels[c.Ref.Kind].(card.Updater)
	if !ok {
		return
	}
	if err := ch.Reply(ctx, c.Ref, []card.ThreadLine{card.ResolvedLine(n.titleOf(c.Key), by, plainReason(reason))}, time.Now()); err != nil {
		slog.Warn("Posting the resolving in the card's thread failed", "error", err)
	}
}

// Reconnect takes the card of a Resolve link back when its alert still fires and the group has no record: a record is
// written from the link (channel reference, key) and the alerts (as the datasource lists them), stale, so Draw redraws
// the card from it, and from then on it is an ordinary open card. base is Grafana's URL for its links. Under Lock.
func (n *Notifier) Reconnect(c card.Claims, alerts []card.Alert, base string) error {
	if _, ok := n.channels[c.Ref.Kind].(card.Updater); !ok {
		return fmt.Errorf("the %s channel can't update cards", c.Ref.Kind)
	}
	if _, ok := n.messages.Get(c.Key); ok {
		return errors.New("the group has a record now")
	}
	p := card.Payload{Status: "firing", ExternalURL: base, Alerts: alerts}
	return n.messages.Put(c.Key, records.Card{Ref: c.Ref, At: time.Now(), Phase: card.Phase(p), Payload: &p,
		Images: n.storeImages(card.GraphImage{}, false), Stale: true})
}
