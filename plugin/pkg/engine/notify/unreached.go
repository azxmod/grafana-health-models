package notify

import (
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// When a team's cards don't reach Teams (docs/contributing/design/shared-teams-bot.md, "When a card doesn't arrive"), the team
// hears it through its contact point: its enriched alerts' rule also reads one series per destination that has been
// failing, next to the open cards (HandleOpenCards). Every cause is the same problem for the team; the next step
// says what it does or whom it asks.

// unreachedWait is how long a destination fails before the team hears of it: two checks and at least a minute, so
// one failed try stays quiet. The wait is here, not on the rule: the rule sends the enriched alerts at once.
func (n *Notifier) unreachedWait() time.Duration {
	return max(2*n.checkEvery(), time.Minute)
}

// unreachedThrough is how the team's alert names each destination.
var unreachedThrough = []struct{ kind, summary, fallback string }{
	{card.KindTeams, "Your health model alerts don't reach Teams through the Teams bot", "Teams refused the cards or didn't answer"},
	{card.KindWorkflow, "Your health model alerts don't reach Teams through your Workflow link", "Teams refused the cards or didn't answer"},
	{card.KindEmail, "Your health model alerts don't reach you by email", "the email wasn't sent"},
	{card.KindSlack, "Your health model alerts don't reach Slack", "Slack refused the cards or didn't answer"},
}

// unreached are the team's destinations that it still has and that have been failing for longer than the wait, as
// enriched alerts' series. Every label stays the same while the problem does: the reason and the next step are the
// channel's plain words, which are the same on every try; an error the channel has no words for may differ from try
// to try, so it isn't a label (the team's settings show it).
func (n *Notifier) unreached(teamID string, now time.Time) []OpenCard {
	var targets map[string]string
	for _, t := range n.operations().Teams {
		if t.ID == teamID {
			targets = t.Targets
		}
	}
	out := []OpenCard{}
	deliveries := n.messages.Deliveries(teamID)
	for _, d := range unreachedThrough {
		del, ok := deliveries[d.kind]
		if targets[d.kind] == "" || !ok || del.OK || now.Sub(del.At) < n.unreachedWait() {
			continue
		}
		reason, next := del.Error, del.Next
		if next == "" {
			reason = d.fallback
			next = "Contact your Grafana admin; your team's settings show the error."
		}
		out = append(out, OpenCard{Labels: map[string]string{
			"alertname": "AzX Health Models enriched", card.EnrichedLabel: "true", "team_id": teamID,
			"problem": "unreached", "through": d.kind, "state": "Not delivered", "severity": "critical",
			"summary":   d.summary,
			"reason":    reason,
			"next_step": next,
		}})
	}
	return out
}
