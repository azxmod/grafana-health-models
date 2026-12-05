package teamsettings

import (
	"context"
	"slices"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/platform/changes"
)

// ValidChannel is the Teams channel ID of a channel override (changes.ValidChannel), which needs the Teams bot.
func (a *API) ValidChannel(c string) (string, error) { return changes.ValidChannel(c, a.HasBot()) }

// ContactPointMissing says whether Grafana no longer has a contact point of that name (deleted, or provisioning
// dropped it). When Grafana's list can't be read it says no: a failed read changes nothing.
func (a *API) ContactPointMissing(ctx context.Context) func(name string) bool {
	names, err := a.contactPointNames(ctx)
	return func(name string) bool { return err == nil && name != "" && !slices.Contains(names, name) }
}

// TeamEmails are a team's email addresses now, for the email channel's replies; a Following copy's team part is the
// team it was made for.
func (a *API) TeamEmails(team string) []string {
	if id, copied := card.FollowOf(team); copied {
		team = id
	}
	return slices.Clone(a.Ops.Get().Teams[team].Email)
}
