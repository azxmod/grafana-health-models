package changes

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// TeamChange.Workflow: nil leaves the link, a pointer to "" removes it, a value that is only white space is ignored
// (the page's WorkflowURL and the settings file both feed it).
func TestTheWorkflowConventionsOfATeamChange(t *testing.T) {
	key := mustKey(t)
	link := "https://prod-12.westus.logic.azure.com:443/workflows/abc/triggers/manual/paths/invoke?api-version=2016-06-01&sig=x"
	set, _, err := ApplyTeam("7", operations.Team{}, TeamChange{Workflow: &link}, TeamEnv{Key: key}, who)
	if err != nil || set.Workflow == "" {
		t.Fatalf("set: %v", err)
	}
	if got, res, err := ApplyTeam("7", set, TeamChange{}, TeamEnv{Key: key}, who); err != nil || got.Workflow != set.Workflow || res.DropWorkflow {
		t.Errorf("nil leaves it: %v", err)
	}
	blank := "  \t"
	if got, res, err := ApplyTeam("7", set, TeamChange{Workflow: &blank}, TeamEnv{Key: key}, who); err != nil || got.Workflow != set.Workflow || res.DropWorkflow || res.What != "" {
		t.Errorf("white space is ignored: %v", err)
	}
	none := ""
	if got, res, err := ApplyTeam("7", set, TeamChange{Workflow: &none}, TeamEnv{Key: key}, who); err != nil || got.Workflow != "" || !res.DropWorkflow {
		t.Errorf("a pointer to the empty string removes it: %v", err)
	}
}
