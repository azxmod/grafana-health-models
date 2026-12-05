package tagread

import (
	"context"
	"errors"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// The Slack channel a declaration sets counts as the team's, so one request sets the channel and a Slack mention.
func TestLookupLaysTheDeclaredSlackChannelOverTheTeam(t *testing.T) {
	r := &Reader{Groups: func(context.Context) ([]card.Tag, error) { return []card.Tag{{ID: "S1", Name: "SRE"}}, nil }}
	if _, problem := r.Lookup(context.Background(), operations.Team{}, true, ""); problem == "" {
		t.Fatal("a team without a Slack channel has no groups to look in")
	}
	tags, problem := r.Lookup(context.Background(), operations.Team{}, true, "C0123456789")
	if problem != "" || len(tags) != 1 || tags[0].ID != "S1" {
		t.Errorf("with the declared channel: %+v %q", tags, problem)
	}
}

// A failed read is kept for a moment, so a chat that is down isn't asked at every planning of the file.
func TestAFailedLookupIsNotAskedAgainAtOnce(t *testing.T) {
	calls := 0
	r := &Reader{Tags: func(context.Context, string) ([]card.Tag, error) { calls++; return nil, errors.New("boom") }}
	team := operations.Team{Channel: "c", TeamsTeam: group}
	for i := 0; i < 3; i++ {
		if _, problem := r.Lookup(context.Background(), team, false, ""); !contains(problem, "boom") {
			t.Fatalf("problem %q", problem)
		}
	}
	if calls != 1 {
		t.Errorf("Graph asked %d times, want 1", calls)
	}
	// The Mentions box's own list is never from the cache
	r.List(context.Background(), team, false)
	if calls != 2 {
		t.Errorf("the box's list asked %d times in all, want 2", calls)
	}
}
