package audit

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

type fakeTeams struct {
	teams   []grafana.Team
	members map[int64][]grafana.TeamMember
	err     error
}

func (f *fakeTeams) Read(context.Context) ([]grafana.Team, map[int64][]grafana.TeamMember, error) {
	return f.teams, f.members, f.err
}

func TestTeamNameKeepsTheLastNameRead(t *testing.T) {
	var n Names
	f := &fakeTeams{teams: []grafana.Team{{ID: 1, Name: "Application team"}}}
	ctx := context.Background()
	if got := n.Team(ctx, f, "1"); got != "Application team" {
		t.Errorf("read: %q", got)
	}
	f.teams, f.err = nil, errors.New("Grafana is down")
	if got := n.Team(ctx, f, "1"); got != "Application team" {
		t.Errorf("a failed read retitled the team: %q", got)
	}
	if got := n.Team(ctx, f, "9"); got != "team 9" {
		t.Errorf("never read: %q", got)
	}
}

func TestAdminsOfAreSorted(t *testing.T) {
	f := &fakeTeams{members: map[int64][]grafana.TeamMember{
		1: {{Login: "zoe", Admin: true}, {Login: "bob"}, {Login: "amy", Admin: true}},
		2: {{Login: "other", Admin: true}},
	}}
	if got := AdminsOf(context.Background(), f, "1"); !slices.Equal(got, []string{"amy", "zoe"}) {
		t.Errorf("%v", got)
	}
	f.err = errors.New("down")
	if got := AdminsOf(context.Background(), f, "1"); got == nil || len(got) != 0 {
		t.Errorf("on error: %#v", got)
	}
}

func TestJoinWhatSkipsEmptyParts(t *testing.T) {
	if got := JoinWhat("a", "", "b"); got != "a, b" {
		t.Errorf("%q", got)
	}
}
