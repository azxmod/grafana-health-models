package changes

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

const secretLink = "https://prod-12.westeurope.logic.azure.com:443/workflows/0123abcd/triggers/manual/paths/invoke?api-version=2016-06-01&sig=TOPSECRET"

func TestTheWorkflowHintHasTheHostAndTheFirstPathSegmentOnly(t *testing.T) {
	for link, want := range map[string]string{
		secretLink:                 "prod-12.westeurope.logic.azure.com/workflows",
		"https://example.test/":    "example.test",
		"https://example.test":     "example.test",
		"https://h.test/a/b?sig=x": "h.test/a",
		"not a link":               "",
	} {
		if got := WorkflowHint(link); got != want {
			t.Errorf("%q: %q, want %q", link, got, want)
		}
	}
}

// No part of the query, or of the path after its first segment, reaches a reply: the hint is kept with the sealed link,
// and the reply of a team has the hint and the flag, never the link.
func TestNoPartOfTheLinkButTheHintReachesAReply(t *testing.T) {
	key := mustKey(t)
	link := secretLink
	team, _, err := ApplyTeam("7", operations.Team{}, TeamChange{Workflow: &link}, TeamEnv{Key: key}, who)
	if err != nil {
		t.Fatal(err)
	}
	if team.WorkflowHint != "prod-12.westeurope.logic.azure.com/workflows" {
		t.Fatalf("hint %q", team.WorkflowHint)
	}
	shown, _ := json.Marshal(team.Shown(key, "7", nil))
	for _, leak := range []string{"TOPSECRET", "sig=", "api-version", "0123abcd", "triggers", "invoke", "?"} {
		if strings.Contains(string(shown), leak) {
			t.Errorf("the reply has %q: %s", leak, shown)
		}
	}
	if !strings.Contains(string(shown), `"workflowHint":"prod-12.westeurope.logic.azure.com/workflows"`) {
		t.Errorf("the reply has no hint: %s", shown)
	}
	// Removed: the hint goes; a link saved before the hint has none, and the reply says only that it is set
	none := ""
	cleared, _, _ := ApplyTeam("7", team, TeamChange{Workflow: &none}, TeamEnv{Key: key}, who)
	if cleared.WorkflowHint != "" {
		t.Errorf("hint after remove: %q", cleared.WorkflowHint)
	}
	old := operations.Team{Workflow: team.Workflow}
	if s := old.Shown(key, "7", nil); !s.WorkflowSet || s.WorkflowHint != "" {
		t.Errorf("an old link: %+v", s)
	}
}

func TestTheFileKeepsWhereItReadTheLinkFrom(t *testing.T) {
	key := mustKey(t)
	link := secretLink
	managed := []string{operations.FieldWorkflow}
	team, _, err := ApplyTeam("7", operations.Team{}, TeamChange{Workflow: &link, WorkflowFrom: "ENGINEERS_WORKFLOW_URL", Managed: &managed}, TeamEnv{Key: key}, who)
	if err != nil || team.WorkflowFrom != "ENGINEERS_WORKFLOW_URL" {
		t.Fatalf("%+v %v", team, err)
	}
	if s := team.Shown(key, "7", nil); s.WorkflowFrom != "ENGINEERS_WORKFLOW_URL" {
		t.Errorf("shown: %+v", s)
	}
	none := []string{}
	if unmanaged, _, _ := ApplyTeam("7", team, TeamChange{Managed: &none}, TeamEnv{Key: key}, who); unmanaged.WorkflowFrom != "" || unmanaged.Workflow == "" {
		t.Errorf("no longer managed: the link stays, where it came from goes: %+v", unmanaged)
	}
}
