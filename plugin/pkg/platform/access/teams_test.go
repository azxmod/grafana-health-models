package access

import (
	"context"
	"errors"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

type readerOf struct {
	teams []grafana.Team
	err   error
}

func (r readerOf) Read(context.Context) ([]grafana.Team, map[int64][]grafana.TeamMember, error) {
	return r.teams, nil, r.err
}

func TestTeamGoneNeedsAReadThatListsTeams(t *testing.T) {
	has := readerOf{teams: []grafana.Team{{ID: 7}}}
	if TeamGone(context.Background(), has, "7") || !TeamGone(context.Background(), has, "8") {
		t.Fatal("a team in the list is there, another is gone")
	}
	for name, r := range map[string]readerOf{"error": {err: errors.New("down")}, "empty": {}} {
		if TeamGone(context.Background(), r, "8") {
			t.Errorf("%s: a failed read says nothing", name)
		}
		if _, ok := TeamIDs(context.Background(), r); ok {
			t.Errorf("%s: not ok", name)
		}
	}
}
