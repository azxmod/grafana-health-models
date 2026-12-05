package notify

import (
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// ReopenWithin is how long after its card resolved the read error ("Grafana can't read Azure") fires again on the
// same card instead of posting a new one: Azure access that flaps is one incident, one card, one thread.
const ReopenWithin = 30 * time.Minute

// reopens says whether a resolved card takes the notification as the same incident coming back: the read error
// fires again within ReopenWithin of the resolve (the card's record, At, so a restart decides the same), and nobody
// closed the card with Resolve. Entity cards post a new card (a card closed for a reason may continue: continuesAfterEnd).
func reopens(c records.Card, p card.Payload, now time.Time) bool {
	lead, firing := p.Lead()
	return c.Resolved && c.Closed == nil && firing && lead.Labels["alertname"] == "DatasourceError" &&
		now.Sub(c.At) < ReopenWithin
}

// flaps says whether a resolved card takes the notification as its alert flapping: an entity's alert fires again within
// the cooldown of the card recovering (counted from the alert's start), nobody closed the card, and the thread hasn't
// told the end of its flapping. The recovery is the time the entity recovered (the resolved alert's end), else when the
// card was resolved; it is returned.
func (n *Notifier) flaps(c records.Card, p card.Payload, now time.Time) (recovered time.Time, ok bool) {
	lead, firing := p.Lead()
	if n.cooldown <= 0 || !c.Resolved || c.Closed != nil || !firing || lead.Labels["alertname"] == "DatasourceError" ||
		c.Timeline == nil || c.Timeline.FlapEnded || c.Payload == nil {
		return time.Time{}, false
	}
	recovered = recoveredAt(c)
	// The alert's own start decides, not when its notification came (Grafana groups and repeats them)
	at := now
	if s := lead.StartsAt; !s.IsZero() && s.Before(now) {
		at = s
	}
	return recovered, max(at.Sub(recovered), 0) < n.cooldown
}
