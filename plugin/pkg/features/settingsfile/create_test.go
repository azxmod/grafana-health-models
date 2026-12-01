package settingsfile

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

const newTeam = "teams:\n  - name: Payments team\n    slackChannel: C0123456789\n"

func TestATeamTheFileListsIsCreatedAndItsSettingsAppliedInTheSameRound(t *testing.T) {
	x := newFixture(t)
	x.write(newTeam)
	x.apply()
	if strings.Join(x.created, ",") != "Payments team" {
		t.Fatalf("created %v", x.created)
	}
	team := x.ops().Teams["12"]
	if team.Slack != "C0123456789" || team.LastChange == nil || team.LastChange.By != Actor {
		t.Errorf("team: %+v", team)
	}
	// Again: nothing is made twice
	x.later()
	x.apply()
	if len(x.created) != 1 {
		t.Errorf("created again: %v", x.created)
	}
}

func TestATeamGrafanaHasIsNotCreated(t *testing.T) {
	x := newFixture(t)
	x.write("teams:\n  - name: platform TEAM\n    slackChannel: C0123456789\n")
	x.apply()
	if len(x.created) != 0 || x.ops().Teams["2"].Slack != "C0123456789" {
		t.Errorf("created %v, team %+v", x.created, x.ops().Teams["2"])
	}
}

func TestATeamNamedOnlyByAModelIsNeverCreated(t *testing.T) {
	x := newFixture(t)
	x.write("models:\n  - name: online-shop\n    owner: Typo team\n")
	x.apply()
	if len(x.created) != 0 || !strings.Contains(x.notes(), "Typo team") {
		t.Errorf("created %v, notes:\n%s", x.created, x.notes())
	}
}

func TestAFailedCreateIsANoteAndTheRestOfTheFileApplies(t *testing.T) {
	x := newFixture(t)
	x.createErr = errors.New("403 forbidden: teams:create")
	x.write(newTeam + "  - name: Platform team\n    email: [ops@example.com]\n")
	x.apply()
	if !strings.Contains(x.notes(), `Team "Payments team" is not created in Grafana: 403`) {
		t.Errorf("notes:\n%s", x.notes())
	}
	if len(x.ops().Teams["2"].Email) != 1 {
		t.Errorf("the rest was not applied: %+v", x.ops().Teams["2"])
	}
	// A refusal is not asked again at every rescan, and its note stays
	x.createErr = nil
	x.now = x.now.Add(rescan)
	x.apply()
	if len(x.created) != 0 || !strings.Contains(x.notes(), "not created") {
		t.Errorf("asked again at once: %v\n%s", x.created, x.notes())
	}
	// A minute on it tries again, and succeeds
	x.later()
	x.apply()
	if strings.Join(x.created, ",") != "Payments team" || x.ops().Teams["12"].Slack == "" {
		t.Errorf("created %v, team %+v", x.created, x.ops().Teams["12"])
	}
}

func TestATeamListThatCantBeReadCreatesNothing(t *testing.T) {
	x := newFixture(t)
	x.write(newTeam)
	x.f.refresh(context.Background()) // plan made while the list reads
	list := x.f.Teams
	x.f.Teams = func(context.Context) ([]grafana.Team, error) { return nil, errors.New("down") }
	x.later()
	x.apply()
	if len(x.created) != 0 {
		t.Errorf("created %v", x.created)
	}
	x.f.Teams = list
}

func TestAnInstanceThatDoesNotHoldTheStateCreatesNothing(t *testing.T) {
	x := newFixture(t)
	x.f.Ops = operations.New(state.Open(state.Use(dbtest.DB(t))), nil) // never runs: doesn't hold
	x.write(newTeam)
	x.apply()
	if len(x.created) != 0 {
		t.Errorf("created %v", x.created)
	}
}

func TestANameGrafanaSaysExistsIsPlannedAgainAtOnce(t *testing.T) {
	x := newFixture(t)
	x.write(newTeam)
	x.f.CreateTeam = func(_ context.Context, name string) (grafana.Team, error) {
		// A person made it between the read and the create
		x.teams = append(x.teams, grafana.Team{ID: 30, Name: name})
		return grafana.Team{}, errors.New("POST /api/teams: 409 Conflict Team name taken")
	}
	x.apply()
	if x.ops().Teams["30"].Slack != "C0123456789" || strings.Contains(x.notes(), "not created") {
		t.Errorf("team %+v, notes:\n%s", x.ops().Teams["30"], x.notes())
	}
}

func TestTeamsRefusedAMomentAgoAreNotReadFor(t *testing.T) {
	x := newFixture(t)
	x.createErr = errors.New("403 forbidden")
	x.write(newTeam)
	x.apply()
	reads := 0
	list := x.f.Teams
	x.f.Teams = func(ctx context.Context) ([]grafana.Team, error) { reads++; return list(ctx) }
	x.now = x.now.Add(rescan)
	x.apply()
	if reads != 0 || !strings.Contains(x.notes(), "not created") {
		t.Errorf("%d reads, notes:\n%s", reads, x.notes())
	}
}
