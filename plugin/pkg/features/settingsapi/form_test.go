package settingsapi

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/changes"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

func TestARefusedFollowLeavesTheTeamUntouched(t *testing.T) {
	x := newFixture(t)
	// The owner subscribed the team to act on the model: following it is refused (403)
	if _, err := x.ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Models = map[string]operations.Model{"custom/online-shop": {Model: ownership.Model{Subscriptions: map[string]ownership.Subscription{
			"2": {Kind: ownership.KindAssigned, Entities: []string{"e-cache"}}}}}}
		return cur, nil
	}); err != nil {
		t.Fatal(err)
	}
	before := x.ops.Get()
	code, out := x.admin("PUT", "/teams/Platform%20team", `{"email":["a@contoso.com"],"follows":[{"model":"online-shop"}]}`)
	if code != 403 {
		t.Fatalf("%d %s", code, out)
	}
	after := x.ops.Get()
	if !reflect.DeepEqual(before.Teams["2"], after.Teams["2"]) || after.Rev(state.KindTeam, "2") != before.Rev(state.KindTeam, "2") {
		t.Errorf("the team changed: %+v", after.Teams["2"])
	}
	if after.Teams["2"].API != nil || len(after.Teams["2"].Email) != 0 {
		t.Errorf("declared or set: %+v", after.Teams["2"])
	}
}

// What GET answers is the form the PUT gave, while the value is what that form made.
func TestGetAnswersTheFormThePutGaveWhileTheValueIsTheSame(t *testing.T) {
	x := newFixture(t)
	for _, body := range []string{
		`{"follows":[{"model":"online-shop"}]}`, // no filter, no entities: all
		`{"follows":[{"model":"ONLINE-shop","entities":["cache"],"filter":"commitments"}]}`,
		`{"slackChannel":"https://contoso.slack.com/archives/C0123456789"}`, // a pasted link is its ID
		`{"contactPoint":"","email":[]}`,                                    // an empty value clears
		`{"emailMembers":true,"slackChannel":""}`,
	} {
		x.must("PUT", "/teams/Platform%20team", body, 200)
		if got := x.must("GET", "/teams/Platform%20team", "", 200); !sameJSON(t, got, body) {
			t.Errorf("PUT %s, GET %s", body, got)
		}
	}
	x.must("PUT", "/teams/Platform%20team", `{"slackChannel":"C0123456789"}`, 200)
	for _, body := range []string{
		`{"teams":[{"team":"Platform team","actsOn":["cache","ORDER queue","web"]}]}`, // every entity: all
		`{"teams":[{"team":"platform TEAM","actsOn":["web","cache"]},{"team":"Application team","follows":"all"}]}`,
		`{"owner":"application team"}`,
	} {
		x.must("PUT", "/models/online-shop", body, 200)
		if got := x.must("GET", "/models/online-shop", "", 200); !sameJSON(t, got, body) {
			t.Errorf("PUT %s, GET %s", body, got)
		}
	}
}

func TestGetAnswersTheCurrentValueOnceAPageChangedIt(t *testing.T) {
	x := newFixture(t)
	x.must("PUT", "/teams/Platform%20team", `{"slackChannel":"https://contoso.slack.com/archives/C0123456789","email":["a@contoso.com"]}`, 200)
	s := "C9999999999"
	next, _, err := changes.ApplyTeam("2", x.ops.Get().Teams["2"], changes.TeamChange{Slack: &s}, changes.TeamEnv{}, audit.Auditor{By: "someone"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := x.ops.Change(func(cur operations.Ops) (operations.Ops, error) { cur.Teams["2"] = next; return cur, nil }); err != nil {
		t.Fatal(err)
	}
	// The channel is the page's value, the email still the form that was sent
	if got := x.must("GET", "/teams/Platform%20team", "", 200); !sameJSON(t, got, `{"slackChannel":"C9999999999","email":["a@contoso.com"]}`) {
		t.Errorf("GET %s", got)
	}
}

func TestARowTheFileAlsoDeclaresIsRefusedOnlyWhenItDiffers(t *testing.T) {
	x := newFixture(t)
	x.must("PUT", "/models/online-shop", `{"teams":[{"team":"Platform team","actsOn":["Cache"]}]}`, 200)
	if _, err := x.ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		m := cur.Models["custom/online-shop"]
		m.ManagedRows = []string{"2"}
		cur.Models["custom/online-shop"] = m
		return cur, nil
	}); err != nil {
		t.Fatal(err)
	}
	x.must("PUT", "/models/online-shop", `{"teams":[{"team":"Platform team","actsOn":["Cache"]}]}`, 200)
	if code, out := x.admin("PUT", "/models/online-shop", `{"teams":[{"team":"Platform team","actsOn":["Cache","Web"]}]}`); code != 423 || !strings.Contains(out, "settings file") {
		t.Errorf("%d %s", code, out)
	}
}

func TestAModelIsEndedFromWhatItWasDeclaredAsWhileNoSourceAnswers(t *testing.T) {
	x := newFixture(t)
	x.must("PUT", "/models/online-shop", `{"notifications":true}`, 200)
	x.models = nil
	x.must("DELETE", "/models/online-shop", "", 204)
	x.must("DELETE", "/models/online-shop", "", 404)
}

// A page save between two PUTs is a difference: what GET recorded is what the PUT made, not what came after.
func TestAPageSaveAfterAModelPutIsShownAsDrift(t *testing.T) {
	x := newFixture(t)
	body := `{"owner":"Application team","teams":[{"team":"Platform team","actsOn":["cache"]}]}`
	x.must("PUT", "/models/online-shop", body, 200)
	if _, err := x.ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		m := cur.Models["custom/online-shop"]
		m.Owner = "2" // the page's owner change
		sub := m.Subscriptions["2"]
		sub.Entities = []string{"e-cache", "e-web"}
		m.Subscriptions["2"] = sub
		cur.Models["custom/online-shop"] = m
		return cur, nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := x.must("GET", "/models/online-shop", "", 200); !sameJSON(t, got, `{"owner":"Platform team","teams":[{"team":"Platform team","actsOn":["Cache","Web"]}]}`) {
		t.Errorf("GET %s", got)
	}
	// The same PUT again puts it back, and GET is the form again
	x.must("PUT", "/models/online-shop", body, 200)
	if got := x.must("GET", "/models/online-shop", "", 200); !sameJSON(t, got, body) {
		t.Errorf("GET %s", got)
	}
}

func TestDeletingANameThatFitsSeveralDeclaredModelsListsThemByName(t *testing.T) {
	x := newFixture(t)
	x.models = append(x.models, [7]string{"azure/a", "example-shop", "t-1", "Contoso", "azure", "sub-1", "rg-a"}, [7]string{"azure/b", "example-shop", "t-2", "Fabrikam", "azure", "sub-2", "rg-b"})
	x.must("PUT", "/models/example-shop?tenant=Contoso", `{"notifications":false}`, 200)
	x.must("PUT", "/models/example-shop?tenant=Fabrikam", `{"notifications":false}`, 200)
	code, out := x.admin("DELETE", "/models/example-shop", "")
	if code != 400 || !strings.Contains(out, "example-shop, tenant Contoso") || !strings.Contains(out, "example-shop, tenant Fabrikam") || strings.Contains(out, "azure/") {
		t.Errorf("%d %s", code, out)
	}
}

func TestTheTeamsCacheIsAskedOnlyByAPut(t *testing.T) {
	x := newFixture(t)
	var asked []string
	x.api.ForgetTeams = func(_ context.Context, id string) { asked = append(asked, id) }
	x.must("GET", "/teams", "", 200)
	x.must("PUT", "/teams/Platform%20team", `{"email":["a@contoso.com"]}`, 200)
	x.must("GET", "/teams/Platform%20team", "", 200)
	x.must("DELETE", "/teams/Platform%20team", "", 204)
	if len(asked) != 1 || asked[0] != "2" {
		t.Errorf("asked %v", asked)
	}
}
