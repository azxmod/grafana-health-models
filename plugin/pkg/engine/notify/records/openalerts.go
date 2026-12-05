package records

import (
	"slices"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// OpenAlert is one alert's open cards: the same alert (model, commitment) that more than one team got is one
// OpenAlert with a Team each. The Alerts page's Handle drawer works on it.
type OpenAlert struct {
	// Base is the alert's group without the team (card.SplitTeamGroup)
	Base                               string
	ModelID, Entity, Commitment, Model string
	Severity, State                    string
	// AzureAlertID is the Azure alert Acknowledge acts on (none: not Azure's, or acknowledged already)
	AzureAlertID string
	// Acknowledged: the Azure alert was acknowledged
	Acknowledged bool
	Fired        time.Time
	Teams        []OpenAlertTeam
}

// Acting is whether a team that acts on the alert (not only Following copies) got its card. The Alerts page's drawer works
// on those; a copy is handled in its team's settings.
func (a OpenAlert) Acting() bool {
	return slices.ContainsFunc(a.Teams, func(t OpenAlertTeam) bool { return !t.Follow })
}

// OpenAlertTeam is one team's card of the alert.
type OpenAlertTeam struct {
	// Team is the Grafana team's ID; Follow: it is the team's Following copy
	Team   string
	Follow bool
	// Group is the team's notification group (card.TeamGroup): what a mute belongs to
	Group string
	// MuteKey is the team's card key in the Mute link (card.MuteKey)
	MuteKey string
	// Cards are the records of the card, one per channel it was posted in
	Cards []card.Claims
}

// OpenAlerts lists the open cards of commitments (not the "can't read" cards), grouped by alert, sorted by base group.
func (s *Records) OpenAlerts() []OpenAlert {
	by := map[string]*OpenAlert{}
	var order []string
	for key, c := range s.Open() {
		if c.Payload == nil {
			continue
		}
		lead, _ := c.Payload.Lead()
		if lead.Labels["alertname"] == "DatasourceError" {
			continue
		}
		group := GroupOfKey(key)
		team, base := card.SplitTeamGroup(group)
		follow := false
		if id, ok := card.FollowOf(team); ok {
			team, follow = id, true
		}
		a := by[base]
		if a == nil {
			a = &OpenAlert{Base: base, ModelID: lead.Labels["model_id"], Entity: lead.Labels["entity"],
				Commitment: lead.Labels["commitment"], Model: lead.Labels["model"], Severity: lead.Labels["severity"], State: lead.Labels["state"]}
			a.Acknowledged = lead.Labels["source"] != "grafana" && strings.EqualFold(lead.Labels["azure_state"], "Acknowledged")
			if l := lead.Labels; l["azure_alert_id"] != "" && !strings.EqualFold(l["azure_state"], "Acknowledged") && l["source"] != "grafana" {
				a.AzureAlertID = l["azure_alert_id"]
			}
			if t, err := time.Parse(time.RFC3339, lead.Labels["fired"]); err == nil {
				a.Fired = t
			}
			by[base] = a
			order = append(order, base)
		}
		i := slices.IndexFunc(a.Teams, func(t OpenAlertTeam) bool { return t.MuteKey == card.MuteKey(group) })
		if i < 0 {
			a.Teams = append(a.Teams, OpenAlertTeam{Team: team, Follow: follow, Group: group, MuteKey: card.MuteKey(group)})
			i = len(a.Teams) - 1
		}
		a.Teams[i].Cards = append(a.Teams[i].Cards, card.Claims{Key: key, Ref: c.Ref})
	}
	slices.Sort(order)
	out := make([]OpenAlert, 0, len(order))
	for _, b := range order {
		a := *by[b]
		slices.SortFunc(a.Teams, func(x, y OpenAlertTeam) int { return strings.Compare(x.MuteKey, y.MuteKey) })
		out = append(out, a)
	}
	return out
}

// OpenAlertOf is the open alert a Mute key (any of its teams') belongs to.
func (s *Records) OpenAlertOf(muteKey string) (OpenAlert, bool) {
	for _, a := range s.OpenAlerts() {
		for _, t := range a.Teams {
			if t.MuteKey == muteKey {
				return a, true
			}
		}
	}
	return OpenAlert{}, false
}
