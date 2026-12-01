package shop

import (
	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// Ops route the shop model's cards to a team of ID "" owning it, all entities (its groups are the notification groups
// themselves, card.TeamGroup) on the fake bot's channel.
func Ops() notify.Operations {
	return notify.Operations{Notifications: true,
		Teams: []notify.Team{{
			Targets: map[string]string{card.KindTeams: "19:chan@thread.tacv2"}}}}
}
