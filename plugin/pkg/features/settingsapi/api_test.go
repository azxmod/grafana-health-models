package settingsapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/changes"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/namesread"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
	"github.com/azxmod/grafana-health-models/pkg/platform/routes"
	"github.com/azxmod/grafana-health-models/pkg/platform/seal"
)

type lister func(q map[string]any) []frames.Frame

func (l lister) ModelLists(_ context.Context, q map[string]any) ([]frames.Frame, error) {
	return l(q), nil
}

type fixture struct {
	t       *testing.T
	api     *API
	ops     *operations.Store
	mux     *http.ServeMux
	models  [][7]string           // id, name, tenant, tenantName, source, subscription, resourceGroup
	labels  map[string]string     // model ID to the picker label (modelList text) where it differs from the name
	tags    []settingsfile.TagRef // the tags of the team's chat
	problem string                // why there are none
	drops   []string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	x := &fixture{t: t}
	x.models = [][7]string{{"custom/online-shop", "online-shop", "default", "", "custom", "", ""}}
	key, err := seal.ParseKey("MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=")
	if err != nil {
		t.Fatalf("no key: %v", err)
	}
	x.ops = operations.New(state.OpenUnlocked(state.Use(dbtest.DB(t))), key)
	x.api = &API{Ops: x.ops,
		Names: namesread.Reader{
			Lists: lister(func(map[string]any) []frames.Frame {
				f := frames.Frame{Cols: map[string][]any{}}
				for _, m := range x.models {
					for i, col := range []string{"value", "text", "tenant", "tenantName", "source", "subscription", "resourceGroup"} {
						f.Cols[col] = append(f.Cols[col], m[i])
					}
					// text is the picker's label (a nested model's carries "· in <model>"), name the model's own name
					f.Cols["name"] = append(f.Cols["name"], m[1])
					if l, ok := x.labels[m[0]]; ok {
						f.Cols["text"][len(f.Cols["text"])-1] = l
					}
				}
				return []frames.Frame{f}
			}),
			Teams: func(context.Context) ([]grafana.Team, error) {
				return []grafana.Team{{ID: 1, Name: "Application team"}, {ID: 2, Name: "Platform team"}}, nil
			},
			Tags: func(context.Context, string, string, string) ([]settingsfile.TagRef, string) {
				return x.tags, x.problem
			},
			Entities: func(context.Context, string) ([]frames.Frame, error) {
				return []frames.Frame{{Cols: map[string][]any{"value": {"e-cache", "e-queue", "e-web"}, "text": {"Cache", "Order queue", "Web"}}}}, nil
			},
		},
		ValidChannel: func(c string) (string, error) { return c, nil },
		SaveFailed: func(w http.ResponseWriter, err error) {
			reply.SaveFailed(w, err, func() string { return "" })
		},
		DropDelivery: func(team, kind string) { x.drops = append(x.drops, team+"/"+kind) },
	}
	// Both teams can receive cards (a subscription needs somewhere to send them)
	if _, err := x.ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Teams = map[string]operations.Team{"1": {Slack: "C1111111111"}, "2": {Slack: "C2222222222"}}
		return cur, nil
	}); err != nil {
		t.Fatal(err)
	}
	x.mux = http.NewServeMux()
	same := func(h http.HandlerFunc) http.HandlerFunc { return h }
	x.api.Routes(x.mux, routes.Wrap{Reads: same, Writes: same})
	return x
}

// do calls the API as a user of that role.
func (x *fixture) do(method, path, body, role string) (int, string) {
	x.t.Helper()
	r := httptest.NewRequest(method, "/settings"+path, strings.NewReader(body))
	r = r.WithContext(backend.WithUser(r.Context(), &backend.User{Login: "sa-1-terraform", Role: role}))
	w := httptest.NewRecorder()
	x.mux.ServeHTTP(w, r)
	return w.Code, strings.TrimSpace(w.Body.String())
}

func (x *fixture) admin(method, path, body string) (int, string) {
	x.t.Helper()
	return x.do(method, path, body, "Admin")
}

func (x *fixture) must(method, path, body string, want int) string {
	x.t.Helper()
	code, out := x.admin(method, path, body)
	if code != want {
		x.t.Fatalf("%s %s: %d %s, want %d", method, path, code, out, want)
	}
	return out
}

// sameJSON reports whether two JSON documents are equal.
func sameJSON(t *testing.T, a, b string) bool {
	t.Helper()
	var x, y any
	if json.Unmarshal([]byte(a), &x) != nil || json.Unmarshal([]byte(b), &y) != nil {
		t.Fatalf("not JSON: %s / %s", a, b)
	}
	ja, _ := json.Marshal(x)
	jb, _ := json.Marshal(y)
	return string(ja) == string(jb)
}

const teamBody = `{"emailMembers":false,"email":["oncall@contoso.com"],"slackChannel":"C0123456789"}`

func TestATeamIsCreatedUpdatedAndRepeatedByTheSamePut(t *testing.T) {
	x := newFixture(t)
	out := x.must("PUT", "/teams/Platform%20team", teamBody, 200)
	if !sameJSON(t, out, teamBody) {
		t.Errorf("the PUT answers %s", out)
	}
	if got := x.must("GET", "/teams/Platform%20team", "", 200); !sameJSON(t, got, teamBody) {
		t.Errorf("GET %s differs from the PUT", got)
	}
	rev := x.ops.Get().Rev(state.KindTeam, "2")
	last := x.ops.Get().Teams["2"].LastChange
	if last == nil || last.By != "sa-1-terraform" {
		t.Errorf("lastChange is by the caller's login: %+v", last)
	}
	x.must("PUT", "/teams/Platform%20team", teamBody, 200)
	if x.ops.Get().Rev(state.KindTeam, "2") != rev {
		t.Error("the same body again wrote the team")
	}
	// An update changes the value; a key left out is no longer managed, and its value stays
	x.must("PUT", "/teams/Platform%20team", `{"email":["a@contoso.com","b@contoso.com"]}`, 200)
	got := x.must("GET", "/teams/Platform%20team", "", 200)
	if !sameJSON(t, got, `{"email":["a@contoso.com","b@contoso.com"]}`) {
		t.Errorf("only what the last PUT named: %s", got)
	}
	if s := x.ops.Get().Teams["2"]; s.Slack != "C0123456789" || s.MembersEmailed() {
		t.Errorf("the values of the keys left out stay: %+v", s)
	}
}

func TestGetOfWhatTheAPIDoesNotManageIsNotFound(t *testing.T) {
	x := newFixture(t)
	x.must("GET", "/teams/Platform%20team", "", 404)
	x.must("GET", "/teams/No%20team", "", 404)
	x.must("GET", "/models/online-shop", "", 404)
}

func TestAMissingTeamIsNotCreated(t *testing.T) {
	x := newFixture(t)
	code, out := x.admin("PUT", "/teams/Ghost", teamBody)
	if code != 404 || !strings.Contains(out, "create it first") {
		t.Errorf("%d %s", code, out)
	}
}

func TestDeleteStopsManagingAndLeavesTheValues(t *testing.T) {
	x := newFixture(t)
	x.must("PUT", "/teams/Platform%20team?lock=true", teamBody, 200)
	x.must("DELETE", "/teams/Platform%20team", "", 204)
	x.must("GET", "/teams/Platform%20team", "", 404)
	s := x.ops.Get().Teams["2"]
	if len(s.Email) != 1 || s.Slack != "C0123456789" || s.API != nil {
		t.Errorf("values stay, the declaration goes: %+v", s)
	}
	// Editable again: a page's change passes
	three := []string{"x@contoso.com"}
	if _, _, err := changes.ApplyTeam("2", s, changes.TeamChange{Email: &three}, changes.TeamEnv{}, audit.Auditor{By: "someone"}); err != nil {
		t.Errorf("the page can change it again: %v", err)
	}
	x.must("DELETE", "/teams/Platform%20team", "", 404)
}

func TestTheSettingsFileWinsOverTheAPI(t *testing.T) {
	x := newFixture(t)
	if _, err := x.ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Teams = map[string]operations.Team{"2": {Managed: []string{operations.FieldEmail}}}
		return cur, nil
	}); err != nil {
		t.Fatal(err)
	}
	code, out := x.admin("PUT", "/teams/Platform%20team", `{"email":["a@contoso.com"]}`)
	if code != 423 || !strings.Contains(out, "settings file") {
		t.Errorf("%d %s", code, out)
	}
	// A setting the file doesn't manage is the API's
	x.must("PUT", "/teams/Platform%20team", `{"slackChannel":"C0123456789"}`, 200)
}

// The API declares a team's Entra ID group like the file does: it is read back, and an ID that isn't a GUID is refused.
func TestTheAPIDeclaresATeamsGroup(t *testing.T) {
	x := newFixture(t)
	const g = "11111111-2222-3333-4444-555555555555"
	x.must("PUT", "/teams/Platform%20team", `{"group":"`+g+`"}`, 200)
	if s := x.ops.Get().Teams["2"]; s.Group != g || !s.SyncsGroup() {
		t.Fatalf("team %+v", s)
	}
	if code, out := x.admin("PUT", "/teams/Platform%20team", `{"group":"Engineers"}`); code != 400 || !strings.Contains(out, "object ID") {
		t.Errorf("%d %s", code, out)
	}
}

func TestTheLockFlagRefusesThePagesButNotTheAPI(t *testing.T) {
	x := newFixture(t)
	x.must("PUT", "/teams/Platform%20team?lock=true", teamBody, 200)
	s := x.ops.Get().Teams["2"]
	if !s.API.Locks(operations.FieldEmail) || s.API.Locks(operations.FieldChannel) {
		t.Fatalf("what is locked: %+v", s.API)
	}
	mails := []string{"x@contoso.com"}
	_, _, err := changes.ApplyTeam("2", s, changes.TeamChange{Email: &mails}, changes.TeamEnv{}, audit.Auditor{By: "someone"})
	if err == nil || !strings.Contains(err.Error(), "settings API") {
		t.Errorf("the page's change is refused with the API's name: %v", err)
	}
	x.must("PUT", "/teams/Platform%20team?lock=true", `{"email":["y@contoso.com"]}`, 200)
	// Without the flag the next PUT unlocks
	x.must("PUT", "/teams/Platform%20team", `{"email":["y@contoso.com"]}`, 200)
	if _, _, err := changes.ApplyTeam("2", x.ops.Get().Teams["2"], changes.TeamChange{Email: &mails}, changes.TeamEnv{}, audit.Auditor{By: "someone"}); err != nil {
		t.Errorf("unlocked: %v", err)
	}
}

func TestOnlyAdminsMayCallIt(t *testing.T) {
	x := newFixture(t)
	for _, role := range []string{"Editor", "Viewer", ""} {
		for _, c := range [][2]string{{"GET", "/teams"}, {"GET", "/models"}, {"PUT", "/teams/Platform%20team"}, {"DELETE", "/models/online-shop"}} {
			if code, _ := x.do(c[0], c[1], `{}`, role); code != 403 {
				t.Errorf("%s %s as %q: %d", c[0], c[1], role, code)
			}
		}
	}
}

func TestABodyWithAnUnknownKeyIsRefused(t *testing.T) {
	x := newFixture(t)
	code, out := x.admin("PUT", "/teams/Platform%20team", `{"colour":"red"}`)
	if code != 400 || !strings.Contains(out, "colour") {
		t.Errorf("%d %s", code, out)
	}
}

func TestTheWorkflowLinkIsStoredSealedAndNeverReturned(t *testing.T) {
	x := newFixture(t)
	link := "https://prod-12.westus.logic.azure.com:443/workflows/abc/triggers/manual/paths/invoke?api-version=2016-06-01&sig=secret"
	body := `{"workflow":"` + link + `"}`
	out := x.must("PUT", "/teams/Platform%20team", body, 200)
	if strings.Contains(out, "secret") || !sameJSON(t, out, `{"workflow":"prod-12.westus.logic.azure.com/workflows"}`) {
		t.Errorf("only the hint: %s", out)
	}
	if s := x.ops.Get().Teams["2"]; s.Workflow == "" || strings.Contains(s.Workflow, "secret") {
		t.Errorf("stored sealed: %q", s.Workflow)
	}
	rev := x.ops.Get().Rev(state.KindTeam, "2")
	x.must("PUT", "/teams/Platform%20team", body, 200)
	if x.ops.Get().Rev(state.KindTeam, "2") != rev {
		t.Error("the same link again wrote the team")
	}
	if got := x.must("GET", "/teams", "", 200); strings.Contains(got, "secret") {
		t.Errorf("the list leaks it: %s", got)
	}
}

const modelBody = `{"owner":"Application team","notifications":true,"teams":[{"team":"Platform team","actsOn":["Order queue","Cache"]},{"team":"Application team","follows":"all","filter":"unhealthy"}]}`

func TestAModelIsDeclaredByName(t *testing.T) {
	x := newFixture(t)
	out := x.must("PUT", "/models/online-shop", modelBody, 200)
	if !sameJSON(t, out, modelBody) {
		t.Errorf("the PUT answers %s", out)
	}
	if got := x.must("GET", "/models/online-shop", "", 200); !sameJSON(t, got, modelBody) {
		t.Errorf("GET %s differs from the PUT", got)
	}
	m := x.ops.Get().Models["custom/online-shop"]
	if m.Owner != "1" || m.OwnerChange == nil || m.OwnerChange.By != "sa-1-terraform" {
		t.Errorf("owner %q by %+v", m.Owner, m.OwnerChange)
	}
	if r := m.Subscriptions["2"]; r.Kind != ownership.KindAssigned || len(r.Entities) != 2 {
		t.Errorf("platform's row: %+v", r)
	}
	rev := x.ops.Get().Rev(state.KindModel, "custom/online-shop")
	x.must("PUT", "/models/online-shop", modelBody, 200)
	if x.ops.Get().Rev(state.KindModel, "custom/online-shop") != rev {
		t.Error("the same body again wrote the model")
	}
	if got := x.must("GET", "/models", "", 200); !strings.Contains(got, `"name":"online-shop"`) {
		t.Errorf("the list: %s", got)
	}
}

func TestDeletingAModelLeavesItsSettings(t *testing.T) {
	x := newFixture(t)
	x.must("PUT", "/models/online-shop?lock=true", modelBody, 200)
	m := x.ops.Get().Models["custom/online-shop"]
	if _, _, err := changes.ApplyOwner(m, changes.OwnerChange{Action: changes.OwnerSet, Team: "2", TeamName: "Platform team"}, audit.Auditor{By: "p"}); err == nil {
		t.Error("the lock refuses the page's owner change")
	}
	x.must("DELETE", "/models/online-shop", "", 204)
	m = x.ops.Get().Models["custom/online-shop"]
	if m.Owner != "1" || len(m.Subscriptions) != 2 || m.API != nil || len(m.APIRows) != 0 {
		t.Errorf("values stay, the declaration goes: %+v", m)
	}
	x.must("GET", "/models/online-shop", "", 404)
}

func TestANameThatFitsSeveralModelsIsRefusedWithTheList(t *testing.T) {
	x := newFixture(t)
	x.models = append(x.models, [7]string{"azure/a", "example-shop", "t-1", "Contoso", "azure", "sub-1", "rg-a"}, [7]string{"azure/b", "example-shop", "t-2", "Fabrikam", "azure", "sub-2", "rg-b"})
	code, out := x.admin("PUT", "/models/example-shop", `{"notifications":false}`)
	if code != 400 || !strings.Contains(out, "matches 2 models") || !strings.Contains(out, "tenant t-1") || !strings.Contains(out, "tenant t-2") {
		t.Errorf("%d %s", code, out)
	}
	x.must("PUT", "/models/example-shop?tenant=Contoso&source=azure", `{"notifications":false}`, 200)
	if m := x.ops.Get().Models["azure/a"]; m.Posting() {
		t.Errorf("notifications of the narrowed model: %+v", m)
	}
	if _, ok := x.ops.Get().Models["azure/b"]; ok {
		t.Error("the other one is untouched")
	}
	x.must("GET", "/models/example-shop?tenant=Contoso", "", 200)
	x.must("GET", "/models/example-shop", "", 400)
}

func TestAModelNoSourceListsYetIsNotFound(t *testing.T) {
	x := newFixture(t)
	code, out := x.admin("PUT", "/models/not-yet", `{"notifications":false}`)
	if code != 404 || !strings.Contains(out, "No source lists a model named not-yet yet; apply again once it exists.") {
		t.Errorf("%d %s", code, out)
	}
	if len(x.ops.Get().Models) != 0 {
		t.Error("nothing is stored for it")
	}
}

func TestAModelPutRefusesWhatCannotBeApplied(t *testing.T) {
	x := newFixture(t)
	for body, want := range map[string]string{
		`{"owner":"Ghost team"}`:                                 "Ghost team",
		`{"alertsSource":"azure"}`:                               "always uses Grafana alerts",
		`{"alertsSource":"nowhere"}`:                             "azure or grafana",
		`{"teams":[{"team":"Platform team","actsOn":["Nope"]}]}`: "no entity named",
	} {
		if code, out := x.admin("PUT", "/models/online-shop", body); code != 400 || !strings.Contains(out, want) {
			t.Errorf("%s: %d %s", body, code, out)
		}
	}
}

func TestTheFileWinsOverTheAPIForAModelToo(t *testing.T) {
	x := newFixture(t)
	if _, err := x.ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Models = map[string]operations.Model{"custom/online-shop": {AlertsSource: "grafana", Managed: []string{operations.FieldNotifications}}}
		return cur, nil
	}); err != nil {
		t.Fatal(err)
	}
	if code, out := x.admin("PUT", "/models/online-shop", `{"notifications":true}`); code != 423 || !strings.Contains(out, "settings file") {
		t.Errorf("%d %s", code, out)
	}
}

func TestATeamFollowsAModelThroughItsOwnPut(t *testing.T) {
	x := newFixture(t)
	x.models = append(x.models, [7]string{"custom/portal", "portal", "default", "", "custom", "", ""})
	body := `{"defaultModels":["portal","online-shop"],"follows":[{"model":"online-shop","entities":["Cache"],"filter":"commitments"}]}`
	out := x.must("PUT", "/teams/Platform%20team?lock=true", body, 200)
	if !sameJSON(t, out, body) {
		t.Errorf("the PUT answers %s", out)
	}
	if got := x.ops.Get().Teams["2"].DefaultModels; len(got) != 2 || got[0] != "custom/portal" || got[1] != "custom/online-shop" {
		t.Errorf("the default models are stored as IDs in the order given: %v", got)
	}
	m := x.ops.Get().Models["custom/online-shop"]
	if r := m.Subscriptions["2"]; r.Kind != ownership.KindFollowing || r.Filter != "commitments" || len(r.Entities) != 1 {
		t.Errorf("row %+v", r)
	}
	if !m.APIRows["2"].Locked {
		t.Error("the row is locked with the flag")
	}
	// Left out of the next PUT: no longer declared, the subscription stays
	x.must("PUT", "/teams/Platform%20team", `{"defaultModels":["portal","online-shop"],"follows":[]}`, 200)
	m = x.ops.Get().Models["custom/online-shop"]
	if len(m.APIRows) != 0 || m.Subscriptions["2"].Kind != ownership.KindFollowing {
		t.Errorf("declaration ended, subscription stays: %+v", m)
	}
}

func TestAGetKeepsAStoredDefaultModelTheListLacksNow(t *testing.T) {
	x := newFixture(t)
	x.models = append(x.models, [7]string{"custom/portal", "portal", "default", "", "custom", "", ""})
	x.must("PUT", "/teams/Platform%20team", `{"defaultModels":["portal","online-shop"]}`, 200)
	// The portal's source is down: it is not listed, and its place in the list stays, as its ID
	x.models = x.models[:1]
	out := x.must("GET", "/teams/Platform%20team", "", 200)
	if !sameJSON(t, out, `{"defaultModels":["custom/portal","online-shop"]}`) {
		t.Errorf("the GET shortened or reordered the list: %s", out)
	}
}
