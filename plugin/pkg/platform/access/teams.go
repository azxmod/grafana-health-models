package access

import (
	"context"
	"strconv"

	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// TeamReader reads Grafana's teams and their members (*Access is one).
type TeamReader interface {
	Read(ctx context.Context) ([]grafana.Team, map[int64][]grafana.TeamMember, error)
}

// TeamIDs are the IDs of the teams Grafana has. ok is false when they could not be read, or Grafana lists none: that is
// read as a failed read, not as every team gone, so a caller that forgets a team only does so when ok.
func TeamIDs(ctx context.Context, r TeamReader) (ids map[string]bool, ok bool) {
	teams, _, err := r.Read(ctx)
	if err != nil || len(teams) == 0 {
		return nil, false
	}
	ids = make(map[string]bool, len(teams))
	for _, t := range teams {
		ids[strconv.FormatInt(t.ID, 10)] = true
	}
	return ids, true
}

// TeamGone is whether Grafana's teams could be read (TeamIDs) and the team is not among them.
func TeamGone(ctx context.Context, r TeamReader, id string) bool {
	ids, ok := TeamIDs(ctx, r)
	return ok && !ids[id]
}
