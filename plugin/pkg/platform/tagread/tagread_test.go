package tagread

import (
	"context"
	"errors"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

const group = "0b1c2d3e-4f50-4162-8394-a5b6c7d8e9f0"

func TestLookupUsesTheDeclaredChannelsTeamsTeamAndCachesTheList(t *testing.T) {
	calls := 0
	var asked string
	r := &Reader{Tags: func(_ context.Context, team string) ([]card.Tag, error) {
		calls++
		asked = team
		return []card.Tag{{ID: "t1", Name: "Oncall"}}, nil
	}}
	stored := operations.Team{Channel: "19:abc@thread.tacv2", TeamsTeam: group}
	link := "https://teams.microsoft.com/l/channel/19%3Aabc%40thread.tacv2/x?groupId=11111111-2222-3333-4444-555555555555&tenantId=t"
	tags, problem := r.Lookup(context.Background(), stored, false, link)
	if problem != "" || len(tags) != 1 || tags[0].ID != "t1" || asked != "11111111-2222-3333-4444-555555555555" {
		t.Fatalf("link: %+v %q asked %q", tags, problem, asked)
	}
	r.Lookup(context.Background(), stored, false, link)
	if calls != 1 {
		t.Errorf("Graph asked %d times, want the second answered from the cache", calls)
	}
	if _, problem := r.Lookup(context.Background(), stored, false, ""); problem != "" || asked != group {
		t.Errorf("the stored Teams team: %q asked %q", problem, asked)
	}
	if _, problem := r.Lookup(context.Background(), stored, false, "19:other@thread.tacv2"); problem == "" {
		t.Error("a bare ID that isn't the stored channel names no Teams team")
	}
}

func TestListSaysWhyThereAreNoTags(t *testing.T) {
	fail := &Reader{Tags: func(context.Context, string) ([]card.Tag, error) { return nil, errors.New("boom") }}
	for _, c := range []struct {
		r     *Reader
		t     operations.Team
		slack bool
		want  string
	}{
		{&Reader{}, operations.Team{Channel: "c", TeamsTeam: group}, false, "Teams bot"},
		{fail, operations.Team{Channel: "c", TeamsTeam: group}, false, "boom"},
		{fail, operations.Team{Channel: "c", TeamsTeam: group, Workflow: "w"}, false, "standard channel"},
		{&Reader{}, operations.Team{Slack: "C1"}, true, "Slack app"},
		{&Reader{Groups: func(context.Context) ([]card.Tag, error) { return nil, nil }}, operations.Team{}, true, "Slack channel first"},
	} {
		if _, problem := c.r.List(context.Background(), c.t, c.slack); !contains(problem, c.want) {
			t.Errorf("%+v: %q, want %q", c.t, problem, c.want)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
