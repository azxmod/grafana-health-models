package mentions

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/tagread"
)

func TestListSaysWhyThereAreNoTags(t *testing.T) {
	group := "0b1c2d3e-4f50-4162-8394-a5b6c7d8e9f0"
	read := func(context.Context, string) ([]card.Tag, error) {
		return []card.Tag{{ID: "2", Name: "sre"}, {ID: "1", Name: "Oncall"}}, nil
	}
	cases := []struct {
		name    string
		api     *tagread.Reader
		team    operations.Team
		problem string
		tags    string
	}{
		{"no bot", &tagread.Reader{}, operations.Team{Channel: "c", TeamsTeam: group}, "Teams bot", ""},
		{"workflow", &tagread.Reader{Tags: read}, operations.Team{Workflow: "w", Channel: "c", TeamsTeam: group}, "standard channel", ""},
		{"no channel", &tagread.Reader{Tags: read}, operations.Team{}, "channel first", ""},
		{"no team", &tagread.Reader{Tags: read}, operations.Team{Channel: "c"}, "paste the channel's link", ""},
		{"graph fails", &tagread.Reader{Tags: func(context.Context, string) ([]card.Tag, error) { return nil, errors.New("boom") }},
			operations.Team{Channel: "c", TeamsTeam: group}, "boom", ""},
		{"tags", &tagread.Reader{Tags: read}, operations.Team{Channel: "c", TeamsTeam: group}, "", "Oncall,sre"},
	}
	for _, c := range cases {
		got := (&API{Reader: c.api}).list(context.Background(), c.team, false)
		var names []string
		for _, tg := range got.Tags {
			names = append(names, tg.Name)
		}
		if !strings.Contains(got.Problem, c.problem) || (c.problem == "") != (got.Problem == "") || strings.Join(names, ",") != c.tags {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}
