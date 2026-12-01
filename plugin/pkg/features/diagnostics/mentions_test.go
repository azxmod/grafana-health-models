package diagnostics

import (
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// A team that mentions tags on a Workflow link, and a card delivered without its mentions, each have a line.
func TestDiagnosticsMentionLines(t *testing.T) {
	f := newDiagFixture(t)
	rule := map[string]string{"Unhealthy": card.MentionOnce}
	_, err := f.a.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Teams = map[string]operations.Team{
			"7": {Workflow: "sealed", Mentions: []card.Mention{{Tag: "t", Name: "oncall", Rules: rule}}},
			"8": {Channel: "channel", Mentions: []card.Mention{{Tag: "t", Name: "oncall", Rules: rule}}},
		}
		return cur, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f.a.Deliveries = func() map[string]map[string]records.Delivery {
		return map[string]map[string]records.Delivery{"8": {card.KindTeams: {At: f.now, OK: true, Warning: "Mentions left out: Teams refused a tag"}}}
	}
	lines := f.get(t, "Editor", "").Lines
	if l := has(t, lines, "mentions-channel-7"); l.Area != areaPlugin || !strings.Contains(l.What, "standard channel") {
		t.Errorf("workflow: %+v", l)
	}
	if l := has(t, lines, "mentions-8-"+card.KindTeams); l.Area != areaPlugin || !strings.Contains(l.What, "without its mentions") || l.Since.IsZero() {
		t.Errorf("warning: %+v", l)
	}
	for _, id := range lineIDs(lines) {
		if id == "mentions-channel-8" {
			t.Errorf("a team with a channel and the bot got the line")
		}
	}
}
