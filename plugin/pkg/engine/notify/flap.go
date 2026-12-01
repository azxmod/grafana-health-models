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

// An alert that fires again within the cooldown of its card recovering continues that card (reopen.go: flaps): the thread
// says the first time, the card shows the count, the timeline has a row each. When the entity stays healthy for the whole
// cooldown the flapping is over: the watcher says so once (flapEnds) and the next failure is a new incident and card. All
// of it is read from the records, so a stop in between changes nothing.

// recoveredAt is when a resolved card's entity recovered: the end of its resolved alert, else when the card was written.
func recoveredAt(c records.Card) time.Time {
	if c.Payload != nil {
		if a, _ := c.Payload.Lead(); !a.EndsAt.IsZero() && a.EndsAt.Before(c.At) {
			return a.EndsAt
		}
	}
	return c.At
}

// flapEnds is the watcher's look at the resolved cards that flapped: one whose entity has stayed healthy for the cooldown
// gets its closing line.
func (n *Notifier) flapEnds(ctx context.Context) {
	if n.cooldown <= 0 {
		return
	}
	for key, c := range n.messages.Flapped() {
		if ctx.Err() != nil {
			return
		}
		if time.Since(recoveredAt(c)) >= n.cooldown {
			n.endFlap(ctx, key)
		}
	}
}

// Cooldown is how long after its card recovered an alert that fires again continues it (0: never); the mute watcher
// keeps an "until it recovers" mute that long after the recovery too.
func (n *Notifier) Cooldown() time.Duration { return n.cooldown }

// endFlap ends a card's flapping (the watcher's look, which doesn't hold n.mu).
func (n *Notifier) endFlap(ctx context.Context, key string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if c, ok := n.messages.Get(key); ok {
		n.endFlapHeld(ctx, key, c)
	}
}

// endFlapHeld ends the flapping of the stored card c: the record first (FlapEnded), then the timeline's row and the line
// in its thread, each card's own (a Following copy gets its end line as it got its start line). The line is told at most
// once (the record says so before it is posted: a stop in between loses it rather than posting it twice) and not when
// the series ran under a mute. n.mu held.
func (n *Notifier) endFlapHeld(ctx context.Context, key string, c records.Card) {
	if !c.Resolved || c.Closed != nil || c.Timeline == nil || c.Timeline.Flapped == 0 || c.Timeline.FlapEnded || c.Payload == nil {
		return
	}
	tl := c.Timeline.Clone()
	tl.FlapEnded = true
	c.Timeline = tl
	if err := n.messages.Put(key, c); err != nil {
		slog.Warn("Saving the end of a card's flapping failed", "card", key, "error", err)
		return
	}
	if tl.FlapMuted {
		return
	}
	line := card.FlapEndLine(n.titleOf(key), tl.Flapped, recoveredAt(c).Sub(tl.FlapFrom))
	if !isCopyKey(key) {
		e := n.eventFor(key, *c.Payload, alertevents.Updated, time.Now())
		e.Card, e.Team = key, plainTeam(TeamOfKey(key))
		e.Key = fmt.Sprintf("flapend|%d|%d", tl.Flapped, tl.Since.UnixMilli())
		e.Detail = map[string]any{"text": card.ThreadSummary([]card.ThreadLine{line})}
		n.emit(e)
	}
	if ch, ok := n.channels[c.Kind].(card.Updater); ok {
		if err := ch.Reply(ctx, c.Ref, []card.ThreadLine{line}, time.Now()); err != nil {
			slog.Warn("Posting the end of the flapping in the card's thread failed", "error", err)
		}
	}
}
