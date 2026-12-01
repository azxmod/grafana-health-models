package changes

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
)

// An entry that can't be resolved keeps the stored mention of its name, but never widens a declared scope: a stored
// mention without one isn't kept for an entry that names models.
func TestAnUnresolvedMentionNeverWidensItsScope(t *testing.T) {
	stored := []card.Mention{
		{Tag: "t1", Name: "Oncall", Rules: map[string]string{"Unhealthy": "once"}},
		{Tag: "t2", Name: "SRE", Rules: map[string]string{"Unhealthy": "once"}, Models: []string{"/m/a"}},
	}
	plan := []settingsfile.MentionPlan{
		{Declared: "oncall", Scoped: true, Unresolved: true}, // its models aren't listed yet
		{Declared: "sre", Scoped: true, Unresolved: true},
	}
	got := MentionsFrom(plan, stored)
	if len(got) != 1 || got[0].Tag != "t2" {
		t.Errorf("kept %+v, want only the scoped SRE", got)
	}
	// Declared without a scope, the stored one stays whatever its scope
	got = MentionsFrom([]settingsfile.MentionPlan{{Declared: "oncall", Unresolved: true}}, stored)
	if len(got) != 1 || got[0].Tag != "t1" {
		t.Errorf("unscoped entry: %+v", got)
	}
}
