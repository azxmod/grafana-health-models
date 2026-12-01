package accesstest

import (
	"context"

	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// TeamList is Grafana's teams: the Application team (ID 1, alice its admin, bob a member), the Platform team (ID 2,
// dana its admin) and the Payments team (ID 3, nobody).
type TeamList struct{}

func (TeamList) Teams(context.Context) ([]grafana.Team, error) {
	return []grafana.Team{{ID: 1, UID: "u1", Name: "Application team"}, {ID: 2, UID: "u2", Name: "Platform team"},
		{ID: 3, UID: "u3", Name: "Payments team"}}, nil
}

func (TeamList) TeamMembers(_ context.Context, id int64) ([]grafana.TeamMember, error) {
	switch id {
	case 1:
		return []grafana.TeamMember{{Login: "alice", Admin: true}, {Login: "bob"}}, nil
	case 2:
		return []grafana.TeamMember{{Login: "dana", Admin: true}, {Login: "erin"}}, nil
	}
	return nil, nil
}

// Access is the rules over TeamList.
func Access() *access.Access { return access.NewFrom(TeamList{}) }
