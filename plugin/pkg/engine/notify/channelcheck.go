package notify

import (
	"context"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// The quiet check (docs/contributing/design/shared-teams-bot.md): a card only says whether a channel takes cards when an alert is
// due, so the watcher also asks each team's channel now and then, without posting (card.Checker: the Teams bot; a
// Workflow link can't be asked). The answer goes into the team's delivery like a card's result, so the team settings and
// the team's alert (unreached.go) know before an alert is missed.

// channelCheckEvery is how often the watcher asks the channels.
const channelCheckEvery = 5 * time.Minute

// checkChannels asks each team's channel of a kind that can be asked, at most every channelCheckEvery.
//   - The check knows the channel takes no card (a card.Failure with Checkable): the delivery fails with its reason.
//   - It passes: a delivery that failed with something the check sees works again, and a channel without a result
//     gets its first. A post that failed for another reason stays failing until a card gets through: the check
//     can't see that reason, so it can't say it is over.
//   - The check itself failed (Teams didn't answer): nothing changes.
func (n *Notifier) checkChannels(ctx context.Context) {
	if time.Since(n.channelsChecked) < channelCheckEvery {
		return
	}
	n.channelsChecked = time.Now()
	for _, t := range n.operations().Teams {
		for kind, target := range t.Targets {
			ch, ok := n.channels[kind].(card.Checker)
			if !ok || target == "" || ctx.Err() != nil {
				continue
			}
			cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			err := ch.Check(cctx, target)
			cancel()
			last, had := n.messages.Deliveries(t.ID)[kind]
			switch {
			case err == nil && (!had || !last.OK && last.Checkable):
				n.noteDelivery(dest{team: t.ID, kind: kind, target: target}, nil)
			case err != nil && card.Checkable(err):
				n.noteDelivery(dest{team: t.ID, kind: kind, target: target}, err)
			}
		}
	}
}
