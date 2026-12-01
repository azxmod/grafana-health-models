package changes

import (
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams"
	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

func TestTeamSettingsAreCleaned(t *testing.T) {
	got, err := cleanTeam(operations.Team{DefaultModels: []string{"custom/Shop"}, Channel: " 19:a@thread.tacv2 "})
	if err != nil || strings.Join(got.DefaultModels, ",") != "custom/Shop" || got.Channel != "19:a@thread.tacv2" {
		t.Errorf("cleaned: %+v %v", got, err)
	}
	for _, bad := range []operations.Team{{Channel: "general"}, {Workflow: "http://x"}} {
		if _, err := cleanTeam(bad); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
}

func TestEmailAddressesAreCleaned(t *testing.T) {
	got, err := cleanTeam(operations.Team{Email: []string{" a@x.com ", "", "b@x.com", "a@x.com"}})
	if err != nil || strings.Join(got.Email, "|") != "a@x.com|b@x.com" {
		t.Errorf("%v %v", got.Email, err)
	}
	for _, bad := range []string{"not an address", "Name <a@x.com>", "a@"} {
		if _, err := cleanTeam(operations.Team{Email: []string{bad}}); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	many := make([]string, maxEmails+1)
	for i := range many {
		many[i] = strings.Repeat("a", i+1) + "@x.com"
	}
	if _, err := cleanTeam(operations.Team{Email: many}); err == nil {
		t.Error("too many addresses accepted")
	}
}

func TestCheckWorkflowLinkAllowsOtherHostsOnlyWithTheFakeChannel(t *testing.T) {
	const other = "https://e2e.example.invalid/workflows/x"
	if checkWorkflowLink(other) == nil {
		t.Error("a host that isn't a Workflow's is accepted")
	}
	if _, err := cleanTeam(operations.Team{Workflow: "http://169.254.169.254/"}); err == nil {
		t.Error("an http link is accepted")
	}
	t.Setenv(teams.FakeServiceEnv, "http://fakechat:9199")
	if err := checkWorkflowLink(other); err != nil {
		t.Errorf("with the fake channel: %v", err)
	}
	if checkWorkflowLink("http://x.example/") == nil {
		t.Error("with the fake channel an http link is accepted")
	}
}

// The contact point is trimmed, and the one that turns alerts into cards is refused.
func TestTheContactPointIsCleaned(t *testing.T) {
	for _, name := range []string{ids.CardContactPoint, "Microsoft Teams (card)"} {
		if _, err := cleanTeam(operations.Team{ContactPoint: name}); err == nil {
			t.Errorf("the card contact point %q accepted", name)
		}
	}
	if got, err := cleanTeam(operations.Team{ContactPoint: " Mail "}); err != nil || got.ContactPoint != "Mail" {
		t.Errorf("cleaned: %+v %v", got, err)
	}
}

func TestDefaultModelsAreCleanedInTheOrderGiven(t *testing.T) {
	got, err := cleanTeam(operations.Team{DefaultModels: []string{" custom/b ", "", "custom/a", "CUSTOM/B", "custom/a"}})
	if err != nil || strings.Join(got.DefaultModels, "|") != "custom/b|custom/a" {
		t.Errorf("%v %v", got.DefaultModels, err)
	}
	if got, _ := cleanTeam(operations.Team{DefaultModels: []string{" ", ""}}); got.DefaultModels != nil {
		t.Errorf("only blanks: %v", got.DefaultModels)
	}
}
