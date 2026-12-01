package records

import (
	"cmp"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// EndedAlert is an alert whose cards were closed for a reason (card.Why: its rule paused or removed, Notifications
// off, its alert gone) and that has no open card: the alert may still be failing, so the Alerts page says what became
// of its card instead of Firing.
type EndedAlert struct {
	ModelID, Entity string
	Why             card.Why
}

// EndedAlerts lists the alerts of commitments whose newest card of a team that acts on it was closed for a reason, and
// that have no open card. Sorted by model and entity.
func (s *Records) EndedAlerts() []EndedAlert {
	open := map[string]bool{}
	for key := range s.Open() {
		_, base := card.SplitTeamGroup(GroupOfKey(key))
		open[base] = true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	best := map[string]Card{}
	for key, c := range s.cards {
		if !c.Resolved || c.Closed == nil || c.Closed.Why == "" || c.Payload == nil {
			continue
		}
		team, base := card.SplitTeamGroup(GroupOfKey(key))
		if _, copied := card.FollowOf(team); copied || open[base] {
			continue
		}
		if prev, ok := best[base]; !ok || c.At.After(prev.At) {
			best[base] = c
		}
	}
	var out []EndedAlert
	for _, c := range best {
		lead, _ := c.Payload.Lead()
		if lead.Labels["model_id"] == "" || lead.Labels["alertname"] == "DatasourceError" {
			continue
		}
		out = append(out, EndedAlert{ModelID: lead.Labels["model_id"], Entity: lead.Labels["entity"], Why: c.Closed.Why})
	}
	slices.SortFunc(out, func(a, b EndedAlert) int {
		return cmp.Or(strings.Compare(a.ModelID, b.ModelID), strings.Compare(a.Entity, b.Entity))
	})
	return out
}
