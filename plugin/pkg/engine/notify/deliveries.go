package notify

import (
	"log/slog"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// noteImage records on the team's delivery that a card went without its graph image and why (too large to embed, a
// Workflow link that can't carry it, no images storage), or ends that warning when a card with its image is delivered.
func (n *Notifier) noteImage(d dest, msg card.Notice) {
	team := d.team
	if id, copied := card.FollowOf(team); copied {
		team = id
	}
	last, ok := n.messages.Deliveries(team)[d.kind]
	if !ok {
		return
	}
	problem := card.MissingImage(msg)
	switch {
	case problem != "":
		if last.ImageWarning == problem {
			return
		}
		slog.Warn("The card went without its graph image", "team", d.team, "reason", problem)
		last.ImageWarning = problem
	case last.ImageWarning != "":
		last.ImageWarning = ""
	default:
		return
	}
	if e := n.messages.SetDelivery(team, d.kind, last); e != nil {
		slog.Warn("Saving the delivery result failed", "team", team, "error", e)
	}
}

// noteDelivery records the result of a post or an update to the destination's team (a Following copy counts for the
// team whose channel it went to). A stop or a state file that isn't ours loses it; the next card writes it again.
func (n *Notifier) noteDelivery(d dest, err error) {
	if d.kind == card.KindEnriched {
		return // a contact point: Grafana sends, and says nothing back
	}
	team := d.team
	if id, copied := card.FollowOf(team); copied {
		team = id
	}
	del := records.Delivery{At: time.Now().UTC(), OK: err == nil}
	if err == nil {
		last := n.messages.Deliveries(team)[d.kind]
		del.Warning, del.ImageWarning = last.Warning, last.ImageWarning // each kept until a card that ends it is delivered
	}
	if err != nil {
		del.Error, del.Next, del.Checkable = card.Explain(err), card.NextStep(err), card.Checkable(err)
	}
	if e := n.messages.SetDelivery(team, d.kind, del); e != nil {
		slog.Warn("Saving the delivery result failed", "team", team, "error", e)
	}
}
