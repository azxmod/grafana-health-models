package resolve

import (
	"context"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// view is what the page found out about a card.
type view struct {
	alerts []card.Alert // what fires now
	info   notify.CardInfo
	key    string // the Mute link's key
}

// inspect reads what fires now and what the records say about the card.
func (s *Resolver) inspect(ctx context.Context, c card.Claims) (view, error) {
	_, grp, _ := strings.Cut(c.Key, "|")
	_, base := card.SplitTeamGroup(grp)
	// The record first: the POST checks it is unchanged once it holds the lock, after the (slow) read of what fires
	info := s.n.CardInfo(c)
	alerts, err := s.fires(ctx, base)
	if err != nil {
		return view{}, err
	}
	return view{alerts: alerts, info: info, key: card.MuteKey(grp)}, nil
}

// fill is the answer's outcome and what the page names: the commitment and its model from the record, else from what
// fires, and the Keep outcome's links.
func (a *answer) fill(v view) {
	a.Outcome = outcome(v)
	lead := v.info.Lead
	if len(lead.Labels) == 0 && len(v.alerts) > 0 {
		lead = v.alerts[0]
	}
	a.Commitment, a.Model = lead.Labels["commitment"], lead.Labels["model"]
	if a.Outcome == Keep {
		a.MuteKey = v.key
		l := v.info.Lead.Labels
		if l["azure_alert_id"] != "" && !strings.EqualFold(l["azure_state"], "Acknowledged") && l["source"] != "grafana" {
			a.AzureAlertID = l["azure_alert_id"]
		}
	}
}

// outcome is what the page offers for what it found. A resolved record of this message is closed whether or not the
// alert fires (a new incident posts a new card, which a mute may hold back: it is not for this page to reopen the old
// one), and a group that has another record is not this message's to take back.
func outcome(v view) string {
	switch {
	case v.info.Same && !v.info.Open:
		return Closed
	case len(v.alerts) == 0:
		return Resolve
	case v.info.Found && !v.info.Same:
		return Replaced
	case v.info.Same:
		return Keep
	}
	return Reconnect
}
