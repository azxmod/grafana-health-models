package access

import (
	"context"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// fakeTeams: the Application team (ID 1, alice its admin, bob a member) and the Platform team (ID 2, carol a member).
type fakeTeams struct{}

func (fakeTeams) Teams(context.Context) ([]grafana.Team, error) {
	return []grafana.Team{{ID: 1, Name: "Application team"}, {ID: 2, Name: "Platform team"}}, nil
}

func (fakeTeams) TeamMembers(_ context.Context, id int64) ([]grafana.TeamMember, error) {
	if id == 1 {
		return []grafana.TeamMember{{Login: "alice", Admin: true}, {Login: "bob"}}, nil
	}
	return []grafana.TeamMember{{Login: "carol", Email: "carol@example.org"}}, nil
}

func user(login, role string) *backend.User { return &backend.User{Login: login, Role: role} }

func TestRules(t *testing.T) {
	ctx := context.Background()
	a := NewFrom(fakeTeams{})
	type check struct {
		name string
		got  func() (bool, error)
		want bool
	}
	for _, c := range []check{
		{"owner's team admin edits the model", func() (bool, error) { return a.MayEditModel(ctx, user("alice", "Viewer"), "1") }, true},
		{"owner's member doesn't", func() (bool, error) { return a.MayEditModel(ctx, user("bob", "Editor"), "1") }, false},
		{"another team's admin doesn't", func() (bool, error) { return a.MayEditModel(ctx, user("alice", "Viewer"), "2") }, false},
		{"an Admin does", func() (bool, error) { return a.MayEditModel(ctx, user("root", "Admin"), "2") }, true},
		{"nobody but Admins edits an unowned model", func() (bool, error) { return a.MayEditModel(ctx, user("alice", "Viewer"), "") }, false},
		{"an Admin edits an unowned model", func() (bool, error) { return a.MayEditModel(ctx, user("root", "Admin"), "") }, true},
		{"a team admin takes for the team", func() (bool, error) { return a.MayTake(ctx, user("alice", "Viewer"), "1") }, true},
		{"not for another team", func() (bool, error) { return a.MayTake(ctx, user("alice", "Viewer"), "2") }, false},
		{"a member can't take", func() (bool, error) { return a.MayTake(ctx, user("bob", "Viewer"), "1") }, false},
		{"members mute", func() (bool, error) { return a.MayMute(ctx, user("bob", "Viewer"), "1") }, true},
		{"an Editor of another team doesn't", func() (bool, error) { return a.MayMute(ctx, user("bob", "Editor"), "2") }, false},
		{"a member by login", func() (bool, error) { return a.InAnyTeam(ctx, "carol", []string{"1", "2"}) }, true},
		{"not by email address", func() (bool, error) { return a.InAnyTeam(ctx, "carol@example.org", []string{"1", "2"}) }, false},
		{"in none of the teams", func() (bool, error) { return a.InAnyTeam(ctx, "bob", []string{"2"}) }, false},
	} {
		if got, err := c.got(); err != nil || got != c.want {
			t.Errorf("%s: %v %v, want %v", c.name, got, err, c.want)
		}
	}
}

func TestWithoutGrafanaNothingIsAllowed(t *testing.T) {
	a := New(nil)
	if ok, err := a.MayEditTeam(context.Background(), user("alice", "Viewer"), "1"); ok || err == nil {
		t.Errorf("allowed without the service account: %v %v", ok, err)
	}
}
