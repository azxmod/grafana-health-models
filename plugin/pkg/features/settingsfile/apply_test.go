package settingsfile

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

type fixture struct {
	t       *testing.T
	f       *File
	dir     string
	now     time.Time
	models  [][7]string           // id, name, tenant, tenantName, source, subscription, resourceGroup
	labels  map[string]string     // model ID to the picker label (modelList text) where it differs from the name
	tags    []settingsfile.TagRef // the tags of the team's chat
	problem string                // why there are none
	env     map[string]string
	// partial: a source did not list its models (the frame the union adds)
	partial bool
	// dsDown: a second datasource failed whole (the union's marker frame)
	dsDown bool
	// entitiesErr: the entities of a model can't be read
	entitiesErr bool
	// teams are Grafana's teams; created the names CreateTeam was asked for, createErr why it fails
	teams     []grafana.Team
	created   []string
	createErr error
	// unjudged says which of the managed models the source did not list completely (the model list's check)
	unjudged func(check []string) []string
}

func newFixture(t *testing.T) *fixture {
	x := &fixture{t: t, dir: t.TempDir(), now: time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC), env: map[string]string{}}
	x.teams = []grafana.Team{{ID: 1, Name: "Application team"}, {ID: 2, Name: "Platform team"}}
	x.models = [][7]string{{"custom/online-shop", "online-shop", "default", "", "custom", "", ""}, {"custom/testdata-demo", "testdata-demo", "default", "", "custom", "", ""}}
	ops := operations.New(state.OpenUnlocked(state.Use(dbtest.DB(t))), nil)
	x.f = New(Deps{Dir: x.dir, Ops: ops, Now: func() time.Time { return x.now },
		Lists: listerFunc(func(q map[string]any) []frames.Frame {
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
			if check, ok := q["check"].([]string); ok && x.unjudged != nil {
				f.Unjudged = x.unjudged(check)
			}
			f.Partial = x.partial // a source failed inside the datasource: its answer says so, with the rows it has
			if x.dsDown {
				return []frames.Frame{f, {Partial: true, Cols: map[string][]any{}}} // a datasource failed whole: the union's marker
			}
			return []frames.Frame{f}
		}),
		Teams: func(context.Context) ([]grafana.Team, error) {
			return x.teams, nil
		},
		CreateTeam: func(_ context.Context, name string) (grafana.Team, error) {
			if x.createErr != nil {
				return grafana.Team{}, x.createErr
			}
			x.created = append(x.created, name)
			t := grafana.Team{ID: int64(10 + len(x.teams)), Name: name}
			x.teams = append(x.teams, t)
			return t, nil
		},
		Tags: func(context.Context, string, string, string) ([]settingsfile.TagRef, string) {
			return x.tags, x.problem
		},
		Entities: func(_ context.Context, id string) ([]frames.Frame, error) {
			if x.entitiesErr {
				return nil, errors.New("not readable")
			}
			return []frames.Frame{{Cols: map[string][]any{"value": {"e-cache", "e-queue"}, "text": {"Cache", "Order queue"}}}}, nil
		},
		ValidChannel: func(c string) (string, error) { return c, nil },
		Env:          func(n string) (string, bool) { v, ok := x.env[n]; return v, ok },
	})
	return x
}

type listerFunc func(q map[string]any) []frames.Frame

func (l listerFunc) ModelLists(_ context.Context, q map[string]any) ([]frames.Frame, error) {
	return l(q), nil
}

// write sets the settings file and lets the next apply look at the folder again.
func (x *fixture) write(body string) { x.writeAs("settings.yaml", body) }

func (x *fixture) writeAs(name, body string) {
	x.t.Helper()
	if err := os.WriteFile(filepath.Join(x.dir, name), []byte(body), 0o644); err != nil {
		x.t.Fatal(err)
	}
	x.later()
}

func (x *fixture) later() { x.now = x.now.Add(2 * time.Minute) }

func (x *fixture) apply() { x.f.Apply(context.Background()) }

func (x *fixture) notes() string {
	var out []string
	for _, n := range x.f.Notes(context.Background()) {
		out = append(out, n.What)
	}
	return strings.Join(out, "\n")
}

func (x *fixture) ops() operations.Ops { return x.f.Ops.Get() }

const declared = `teams:
  - name: Platform team
    email: [ops@example.com]
    emailMembers: false
    slackChannel: C0123456789
models:
  - name: online-shop
    owner: Application team
    notifications: true
    teams:
      - team: Platform team
        actsOn: [Cache]
`

func TestTheFileIsAppliedAsTheSettingsFileAndManagesWhatItSets(t *testing.T) {
	x := newFixture(t)
	x.write(declared)
	x.apply()
	ops := x.ops()
	team := ops.Teams["2"]
	if team.Slack != "C0123456789" || len(team.Email) != 1 || team.MembersEmailed() || team.LastChange == nil || team.LastChange.By != Actor {
		t.Fatalf("team: %+v", team)
	}
	if strings.Join(team.Managed, ",") != "email,emailMembers,slack" {
		t.Errorf("managed: %v", team.Managed)
	}
	m := ops.ModelOf("custom/online-shop")
	if m.Owner != "1" || m.OwnerChange == nil || m.OwnerChange.By != Actor || m.Subscriptions["2"].Entities[0] != "e-cache" || !m.Posting() {
		t.Fatalf("model: %+v", m)
	}
	if strings.Join(m.Managed, ",") != "notifications,owner" || strings.Join(m.ManagedRows, ",") != "2" {
		t.Errorf("managed: %v %v", m.Managed, m.ManagedRows)
	}
}

func TestApplyingAgainChangesNothing(t *testing.T) {
	x := newFixture(t)
	x.write(declared)
	x.apply()
	teamRev, modelRev := x.ops().Rev(state.KindTeam, "2"), x.ops().Rev(state.KindModel, "custom/online-shop")
	last := x.ops().Teams["2"].LastChange
	x.later()
	x.apply()
	x.later()
	x.apply()
	if x.ops().Rev(state.KindTeam, "2") != teamRev || x.ops().Rev(state.KindModel, "custom/online-shop") != modelRev || x.ops().Teams["2"].LastChange != last && !x.ops().Teams["2"].LastChange.At.Equal(last.At) {
		t.Errorf("revisions %d %d, lastChange %+v", x.ops().Rev(state.KindTeam, "2"), x.ops().Rev(state.KindModel, "custom/online-shop"), x.ops().Teams["2"].LastChange)
	}
}

func TestADeclaredModelThatNoSourceListsWaitsAndIsAppliedWhenItAppears(t *testing.T) {
	x := newFixture(t)
	x.write("models:\n  - name: later-shop\n    owner: Platform team\n")
	x.apply()
	if !strings.Contains(x.notes(), `No source lists a model named "later-shop"`) || len(x.ops().Models) != 0 {
		t.Fatalf("waiting: %q, %d models", x.notes(), len(x.ops().Models))
	}
	x.models = append(x.models, [7]string{"custom/later-shop", "later-shop", "default", "", "custom", "", ""})
	x.later()
	x.apply()
	if x.ops().ModelOf("custom/later-shop").Owner != "2" || strings.Contains(x.notes(), "later-shop") {
		t.Errorf("owner %q, notes %q", x.ops().ModelOf("custom/later-shop").Owner, x.notes())
	}
	// Created again under another ID: the new model gets the settings, the old entry stops being managed
	x.models[2] = [7]string{"custom/later-shop-2", "later-shop", "default", "", "custom", "", ""}
	x.later()
	x.apply()
	if x.ops().ModelOf("custom/later-shop-2").Owner != "2" || len(x.ops().ModelOf("custom/later-shop").Managed) != 0 {
		t.Errorf("moved: %+v / %+v", x.ops().ModelOf("custom/later-shop-2"), x.ops().ModelOf("custom/later-shop"))
	}
}

func TestRemovingAnEntryStopsManagingAndKeepsTheValues(t *testing.T) {
	x := newFixture(t)
	x.write(declared)
	x.apply()
	x.write("# nothing declared\n")
	x.apply()
	ops := x.ops()
	if len(ops.Teams["2"].Managed) != 0 || ops.Teams["2"].Slack != "C0123456789" {
		t.Errorf("team: %+v", ops.Teams["2"])
	}
	m := ops.ModelOf("custom/online-shop")
	if len(m.Managed) != 0 || len(m.ManagedRows) != 0 || m.Owner != "1" || len(m.Subscriptions) != 1 {
		t.Errorf("model: %+v", m)
	}
}

func TestABrokenFileUnmanagesNothing(t *testing.T) {
	x := newFixture(t)
	x.write(declared)
	x.apply()
	x.write("models: [")
	x.apply()
	if ns := x.f.Notes(context.Background()); len(x.ops().ModelOf("custom/online-shop").Managed) == 0 || len(ns) != 1 ||
		!strings.HasPrefix(ns[0].Where, "settings.yaml") || strings.Contains(ns[0].What, "settings.yaml") {
		t.Errorf("managed %v, notes %q", x.ops().ModelOf("custom/online-shop").Managed, x.notes())
	}
}

func TestANameThatMatchesSeveralModelsIsAppliedToNone(t *testing.T) {
	x := newFixture(t)
	x.models = append(x.models, [7]string{"/s/1/example-shop", "example-shop", "t1", "Contoso", "azure", "s1", "rg-a"}, [7]string{"/s/2/example-shop", "example-shop", "t2", "Fabrikam", "azure", "s2", "rg-b"})
	x.write("models:\n  - name: example-shop\n    owner: Platform team\n")
	x.apply()
	if len(x.ops().Models) != 0 || !strings.Contains(x.notes(), "matches 2 models") {
		t.Errorf("%d models, %q", len(x.ops().Models), x.notes())
	}
	x.write("models:\n  - name: example-shop\n    tenant: Fabrikam\n    owner: Platform team\n")
	x.apply()
	if x.ops().ModelOf("/s/2/example-shop").Owner != "2" || x.ops().ModelOf("/s/1/example-shop").Owner != "" {
		t.Errorf("narrowed: %+v", x.ops().Models)
	}
}

func TestAnEntryWithANameWinsOverAPattern(t *testing.T) {
	x := newFixture(t)
	x.write("models:\n  - match: \"*\"\n    owner: Platform team\n    notifications: false\n  - name: online-shop\n    owner: Application team\n")
	x.apply()
	if x.ops().ModelOf("custom/online-shop").Owner != "1" || x.ops().ModelOf("custom/testdata-demo").Owner != "2" || x.ops().ModelOf("custom/online-shop").Posting() {
		t.Errorf("%+v", x.ops().Models)
	}
}

func TestWhatCantBeAppliedLeavesTheRestOfTheEntryApplied(t *testing.T) {
	x := newFixture(t)
	x.createErr = errors.New("forbidden")
	x.write("teams:\n  - name: Platform team\n    teamsChannel: general\n    workflow: $MISSING\n    slackChannel: C0123456789\n  - name: Ghost\n    emailMembers: false\n")
	x.apply()
	team := x.ops().Teams["2"]
	if team.Slack != "C0123456789" || team.Channel != "" || strings.Join(team.Managed, ",") != "slack" {
		t.Errorf("team: %+v", team)
	}
	for _, want := range []string{"channel is not applied", "environment has no MISSING", `Team "Ghost" is not created in Grafana: forbidden`} {
		if !strings.Contains(x.notes(), want) {
			t.Errorf("no %q in:\n%s", want, x.notes())
		}
	}
}

func TestTheWorkflowLinkComesFromTheEnvironmentSealed(t *testing.T) {
	x := newFixture(t)
	key, err := sealKey()
	if err != nil {
		t.Skip(err)
	}
	x.f.Ops = operations.New(state.OpenUnlocked(state.Use(dbtest.DB(t))), key)
	x.env["WORKFLOW"] = "https://prod-12.westus.logic.azure.com:443/workflows/abc/triggers/manual/paths/invoke?api-version=2016-06-01&sig=x"
	x.write("teams:\n  - name: Platform team\n    workflow: $WORKFLOW\n")
	x.apply()
	team := x.ops().Teams["2"]
	link, _ := team.Link(key, "2")
	if link != x.env["WORKFLOW"] || strings.Contains(team.Workflow, "logic.azure.com") {
		t.Errorf("link %q stored as %q", link, team.Workflow)
	}
	rev := x.ops().Rev(state.KindTeam, "2")
	x.later()
	x.apply()
	if x.ops().Rev(state.KindTeam, "2") != rev {
		t.Error("the same link again rewrote the team")
	}
}

func TestADefaultModelNotListedYetIsLeftOutWithANoteAndTheListIsAppliedAgainWhenItAppears(t *testing.T) {
	x := newFixture(t)
	x.write("teams:\n  - name: Platform team\n    defaultModels: [later-shop, online-shop]\n")
	x.apply()
	if got := strings.Join(x.ops().Teams["2"].DefaultModels, ","); got != "custom/online-shop" {
		t.Fatalf("the listed model only: %q", got)
	}
	if !strings.Contains(x.notes(), `No source lists a model named "later-shop"`) {
		t.Errorf("notes: %q", x.notes())
	}
	// It appears: the list is applied again, in the file's order
	x.models = append(x.models, [7]string{"custom/later-shop", "later-shop", "default", "", "custom", "", ""})
	x.later()
	x.apply()
	if got := strings.Join(x.ops().Teams["2"].DefaultModels, ","); got != "custom/later-shop,custom/online-shop" {
		t.Errorf("applied again: %q", got)
	}
	if strings.Contains(x.notes(), "later-shop") {
		t.Errorf("notes: %q", x.notes())
	}
}
