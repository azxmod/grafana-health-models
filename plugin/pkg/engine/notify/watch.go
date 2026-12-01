package notify

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/images"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// The watcher: Grafana only notifies when the commitment's own Azure alert changes, so a dependency that fails
// later (or recovers) while the commitment stays Unhealthy would show nowhere. The app looks at its open cards
// itself, every check interval (the app's settings): when the failing path below the commitment changed (nested models
// and their insides included), it posts the changes in its thread and redraws the card.

// DefaultCheck is how often the watcher looks at the open cards until SetCheck is called.
const DefaultCheck = 30 * time.Second

// SetCheck sets how often the watcher looks at the open cards: the check interval the alert rules run at (in the
// plugin, the datasource's checkInterval, which the app reads every minute).
func (n *Notifier) SetCheck(every time.Duration) { n.every.Store(&every) }

func (n *Notifier) checkEvery() time.Duration {
	if d := n.every.Load(); d != nil {
		return *d
	}
	return DefaultCheck
}

// Start runs the watcher until ctx ends (it blocks): its rounds end mutes that ran out (any channel) and apply the
// maintenance windows (Hooks), then check the open cards (channels that update them). The app starts it while its
// instance holds the state file. Notifications off: the rounds do nothing, so no redraws and no thread replies either.
func (n *Notifier) Start(ctx context.Context) {
	if len(n.channels) == 0 {
		return
	}
	n.Watch(ctx)
}

// Watch makes a round at once (what came due while the plugin was stopped), then every check interval, read again
// each round so a changed setting applies. Each round is work on the state (state.Store.Begin): it stops when
// the instance lets the file go.
func (n *Notifier) Watch(ctx context.Context) {
	for {
		if !n.Off() {
			done, err := n.messages.State().Begin()
			if err != nil {
				return // released: another instance watches now
			}
			n.round(ctx)
			done()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(n.checkEvery()):
		}
	}
}

// round is one round of the watcher.
func (n *Notifier) round(ctx context.Context) {
	for _, step := range n.rounds {
		step(ctx) // the mutes that ran out, the windows that came due (Hooks)
	}
	n.pruneEvents(ctx)
	n.renewLinks(ctx)
	n.redrawStale(ctx)
	n.flapEnds(ctx)
	n.checkChannels(ctx)
	// What the Alertmanager has is read once for the round's cards (checkGone)
	list, ok := n.readActive(ctx)
	n.snap = &activeSnapshot{list: list, ok: ok}
	defer func() { n.snap = nil }()
	for key := range n.messages.Open() {
		if ctx.Err() != nil {
			break
		}
		n.check(ctx, key)
	}
}

// check looks at one open card's failing path (images.Renderer.Of) and compares it with the card's timeline
// (card.Timeline, on its record): what changed is one reply in the thread, and the card is drawn again when the path
// it was drawn with changed, at most every redrawEvery. A card without a timeline (from before) takes the path as
// it is, saying nothing.
func (n *Notifier) check(ctx context.Context, key string) {
	c, ok := n.messages.Get(key)
	if _, updates := n.channels[c.Kind].(card.Updater); !ok || !updates || c.Resolved || c.Payload == nil {
		return // posted by a channel that can't redraw it
	}
	if c.Timeline != nil && !c.Timeline.ResolveHeld.IsZero() && time.Since(c.Timeline.ResolveHeld) >= resolveGrace {
		n.closeHeld(ctx, key)
		return
	}
	if n.checkGone(ctx, key, c) {
		return
	}
	a, _ := c.Payload.Lead()
	if a.Labels["model_id"] == "" || a.Labels["alertname"] == "DatasourceError" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	_, path := n.pics.Of(ctx, *c.Payload, false, images.Stable{}, nil)
	if path == nil {
		return // couldn't be read: nothing to compare
	}
	var img card.GraphImage
	due := redrawDue(c.Timeline, path, time.Now())
	if due {
		state := ""
		if _, firing := c.Payload.Lead(); firing {
			state = a.Labels["state"]
		}
		img = n.pics.Image(ctx, a.Labels["model"], a.Labels["model_id"], a.Labels["entity"], state, n.stableImage(*c.Payload))
	}

	// What holds the card is read before the lock (maintenance reads the model's graph)
	group := records.GroupOfKey(key)
	team, _ := card.SplitTeamGroup(group)
	m := n.holdOf(ctx, group, *c.Payload)
	n.mu.Lock()
	defer n.mu.Unlock()
	cur, ok := n.messages.Get(key)
	if !ok || cur.Resolved || !cur.Same(c.Ref) {
		return // resolved or replaced meanwhile
	}
	now := time.Now()
	if cur.Timeline == nil {
		since := card.OpenedAt(*cur.Payload, now)
		cur.Timeline = &card.Timeline{Since: since, Number: n.incidentNumber(*cur.Payload, since), Ends: path.Ends, Drawn: path.Sig(), Redrawn: now}
		if err := n.messages.Put(key, cur); err != nil {
			slog.Warn("Saving the card's timeline failed", "error", err)
		}
		return
	}
	tl := cur.Timeline.Clone()
	before, _ := json.Marshal(tl)
	lines := tl.Step(now, path)
	redrawn := due && redrawDue(tl, path, now)
	if redrawn {
		// A muted commitment's card is redrawn without a thread reply
		if err := n.redraw(ctx, n.channels[cur.Kind].(card.Updater), key, &cur, card.Notice{Payload: *cur.Payload, Team: team, Image: img, Mute: m.OnCard()}); err != nil {
			slog.Warn("Redrawing the card after its failing path changed failed", "error", err)
			return
		}
		cur.Images = n.storeImages(img, n.embedsFor(cur.Kind))
		tl.Drawn, tl.Redrawn = path.Sig(), now
		if cur.Timeline != nil && cur.Timeline.Notified == nil {
			tl.Notified = nil // the chat refused the tags (redraw)
		}
	}
	var replies []card.Reply
	if m != nil {
		tl.Drop() // a muted commitment's card says nothing
	} else {
		replies = tl.Release(now, now, lines, false)
	}
	notify := make([][]card.Tag, len(replies))
	_, firing := cur.Payload.Lead()
	if !isCopyKey(key) {
		for i, r := range replies {
			notify[i] = n.mentionFor(cur.Kind, team, modelOf(*cur.Payload), tl, cur.Phase, firing, r, now)
		}
	}
	shown := showMentioned(tl, notify) // drawn on the card after the reply
	if shown {
		cur.Stale = true // stored stale: a stop before the redraw is finished by redrawStale
	}
	if after, _ := json.Marshal(tl); string(before) != string(after) || redrawn {
		cur.Timeline = tl
		if err := n.messages.Put(key, cur); err != nil {
			slog.Warn("Saving the card's timeline failed", "error", err)
			return
		}
	}
	for i, r := range replies {
		if err := n.sendReply(ctx, dest{team: team, kind: cur.Kind}, cur.Ref, r, notify[i]); err != nil {
			slog.Warn("Posting the path's changes in the card's thread failed", "error", err)
		}
	}
	if shown {
		notice := card.Notice{Payload: *cur.Payload, Team: team, Image: n.pics.Restore(cur.Images), Mute: m.OnCard()}
		if err := n.redraw(ctx, n.channels[cur.Kind].(card.Updater), key, &cur, notice); err != nil {
			slog.Warn("Drawing the tags a reply mentioned on the card failed", "error", err)
			return
		}
		cur.Stale = false
		if err := n.messages.Put(key, cur); err != nil {
			slog.Warn("Saving the card failed", "error", err)
		}
	}
}

// redrawEvery is how often the watcher draws a card again for a changed path: a failing dependency that comes and
// goes doesn't render the card each time.
const redrawEvery = 3 * time.Minute

// redrawDue is whether the path differs from the one the card was drawn with, and the last redraw is long enough ago.
func redrawDue(tl *card.Timeline, path *card.Path, now time.Time) bool {
	return tl != nil && path.Sig() != tl.Drawn && now.Sub(tl.Redrawn) >= redrawEvery
}
