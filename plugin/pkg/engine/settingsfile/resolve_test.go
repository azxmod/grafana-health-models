package settingsfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func inputs() Inputs {
	return Inputs{
		Models: []Listed{
			{ID: "custom/online-shop", Name: "online-shop", Tenant: "default", Source: "custom"},
			{ID: "custom/testdata-demo", Name: "testdata-demo", Tenant: "default", Source: "custom"},
			{ID: "custom/testdata-states", Name: "testdata-states", Tenant: "default", Source: "custom"},
			{ID: "/subscriptions/s1/resourceGroups/rg-a/providers/x/example-shop", Name: "example-shop", Tenant: "t-contoso", TenantName: "Contoso", Subscription: "s1", ResourceGroup: "rg-a", Source: "azure"},
			{ID: "/subscriptions/s2/resourceGroups/rg-b/providers/x/example-shop", Name: "example-shop", Tenant: "t-fabrikam", TenantName: "Fabrikam", Subscription: "s2", ResourceGroup: "rg-b", Source: "azure"},
		},
		Teams: []TeamRef{{"1", "Application team"}, {"2", "Platform team"}},
		Entities: func(string) (EntityList, error) {
			return EntityList{ByName: map[string][]string{"cache": {"e-cache"}, "order queue": {"e-queue"}, "twin": {"e-1", "e-2"}}, All: []string{"e-cache", "e-queue", "e-1", "e-2"}}, nil
		},
		Env: func(n string) (string, bool) { return "https://example.test/" + n, n == "WORKFLOW" },
	}
}

func parse(t *testing.T, yaml string) Entries {
	t.Helper()
	e, errs := Parse("a.yaml", []byte(yaml))
	if len(errs) > 0 {
		t.Fatalf("parse: %v", errs)
	}
	return e
}

func notes(p Plan) string {
	var out []string
	for _, n := range p.Notes {
		out = append(out, n.What)
	}
	return strings.Join(out, "\n")
}

func TestANameMatchesOneModelAndWaitsForOneThatIsNotListed(t *testing.T) {
	p := Resolve(parse(t, "models:\n  - name: online-shop\n    owner: Application team\n  - name: not-yet\n    owner: Platform team\n"), inputs())
	m := p.Models["custom/online-shop"]
	if m == nil || m.Owner == nil || *m.Owner != "1" {
		t.Fatalf("plan: %+v", p.Models)
	}
	if len(p.Models) != 1 || len(p.Notes) != 1 || !p.Notes[0].Waiting || p.Notes[0].Severity != "info" {
		t.Errorf("waiting: %s", notes(p))
	}
	if n := p.Notes[0]; n.Where != "a.yaml:4" || n.Model != "not-yet" || n.ModelID != "" || strings.Contains(n.What, "a.yaml") {
		t.Errorf("a waiting note names its place, and no model ID: %+v", n)
	}
	// A note about a model that is listed carries its ID, for the link
	q := Resolve(parse(t, "models:\n  - name: online-shop\n    owner: Ghost team\n"), inputs())
	if n := q.Notes[0]; n.Where != "a.yaml:2" || n.ModelID != "custom/online-shop" || strings.Contains(n.What, "online-shop") {
		t.Errorf("a note about a listed model: %+v", n)
	}
	in := inputs()
	in.Models = append(in.Models, Listed{ID: "custom/not-yet", Name: "not-yet", Tenant: "default", Source: "custom"})
	if p := Resolve(parse(t, "models:\n  - name: not-yet\n    owner: Platform team\n"), in); p.Models["custom/not-yet"] == nil {
		t.Error("once a model of the name appears the declaration applies to it")
	}
}

func TestANameThatMatchesSeveralModelsIsAppliedToNoneAndSaysWhichFieldToAdd(t *testing.T) {
	p := Resolve(parse(t, "models:\n  - name: example-shop\n    owner: Application team\n"), inputs())
	if len(p.Models) != 0 || len(p.Notes) != 1 || !strings.Contains(p.Notes[0].What, "matches 2 models") || !strings.Contains(p.Notes[0].What, "add tenant or subscription or resourceGroup") {
		t.Errorf("%s", notes(p))
	}
	for _, narrow := range []string{"tenant: Contoso", "tenant: t-fabrikam", "subscription: s1", "resourceGroup: rg-b"} {
		p := Resolve(parse(t, "models:\n  - name: example-shop\n    "+narrow+"\n    owner: Application team\n"), inputs())
		if len(p.Models) != 1 || len(p.Notes) != 0 {
			t.Errorf("%s: %d models, %s", narrow, len(p.Models), notes(p))
		}
	}
}

func TestAnEntryWithANameWinsOverAPatternFieldByField(t *testing.T) {
	p := Resolve(parse(t, `models:
  - match: "testdata-*"
    owner: Platform team
    notifications: false
  - name: testdata-demo
    owner: Application team
`), inputs())
	demo, states := p.Models["custom/testdata-demo"], p.Models["custom/testdata-states"]
	if *demo.Owner != "1" || demo.Notifications == nil || *demo.Notifications {
		t.Errorf("the name entry's owner, the pattern's notifications: %+v", demo)
	}
	if *states.Owner != "2" || len(p.Notes) != 0 {
		t.Errorf("the pattern alone: %+v %s", states, notes(p))
	}
}

func TestTwoPatternsThatDisagreeTheFirstWinsWithANote(t *testing.T) {
	p := Resolve(parse(t, `models:
  - match: "testdata-*"
    owner: Platform team
  - match: "*-demo"
    owner: Application team
`), inputs())
	if *p.Models["custom/testdata-demo"].Owner != "2" {
		t.Errorf("owner %v", *p.Models["custom/testdata-demo"].Owner)
	}
	if len(p.Notes) != 1 || !strings.Contains(p.Notes[0].What, "the first wins") {
		t.Errorf("%s", notes(p))
	}
}

func TestWhatCantBeAppliedIsANoteAndTheRestOfTheEntryApplies(t *testing.T) {
	p := Resolve(parse(t, `teams:
  - name: Platform team
    workflow: $MISSING
    slackChannel: C0123456789
  - name: No such team
    emailMembers: false
models:
  - name: online-shop
    owner: Ghost team
    notifications: false
    teams:
      - team: Platform team
        actsOn: [Cache, Nonexistent, Twin]
`), inputs())
	if t2 := p.Teams["2"]; t2 == nil || t2.Slack == nil || t2.Workflow != nil {
		t.Errorf("team: %+v", t2)
	}
	m := p.Models["custom/online-shop"]
	if m.Owner != nil || m.Notifications == nil {
		t.Errorf("model: %+v", m)
	}
	if got := m.Rows["2"]; got.Kind != "assigned" || len(got.Entities) != 1 || got.Entities[0] != "e-cache" {
		t.Errorf("the entity that exists and is unique: %+v", got)
	}
	for _, want := range []string{"environment has no MISSING", `no team of that name`, `no team "Ghost team"`, `no entity named "Nonexistent"`, `entities are named "Twin"`} {
		if !strings.Contains(notes(p), want) {
			t.Errorf("no note %q in:\n%s", want, notes(p))
		}
	}
}

func TestASubscriptionDeclaredUnderTheTeamAndTheModelIsAppliedFromNeither(t *testing.T) {
	p := Resolve(parse(t, `teams:
  - name: Platform team
    follows:
      - model: online-shop
models:
  - name: online-shop
    teams:
      - team: Platform team
        follows: all
        filter: unhealthy
      - team: Application team
        actsOn: all
`), inputs())
	rows := p.Models["custom/online-shop"].Rows
	if _, there := rows["2"]; there || len(rows["1"].Entities) != 4 {
		t.Errorf("rows: %+v", rows)
	}
	if !strings.Contains(notes(p), "declared more than once") {
		t.Errorf("%s", notes(p))
	}
}

func TestAFileThatDoesNotValidateDeclaresNothing(t *testing.T) {
	for name, y := range map[string]string{
		"unknown field":     "models:\n  - name: a\n    colour: red\n",
		"alertOn is gone":   "models:\n  - name: a\n    alertOn: every\n",
		"both name, match":  "models:\n  - name: a\n    match: a*\n    owner: x\n",
		"literal link":      "teams:\n  - name: a\n    workflow: https://example.test/x\n",
		"bad entities":      "models:\n  - name: a\n    teams:\n      - team: t\n        actsOn: everything\n",
		"acts and follows":  "models:\n  - name: a\n    teams:\n      - team: t\n        actsOn: all\n        follows: all\n",
		"custom with azure": "models:\n  - name: a\n    source: custom\n    alertsSource: azure\n",
	} {
		e, errs := Parse("f.yaml", []byte(y))
		if len(errs) == 0 || len(e.Models)+len(e.Teams) != 0 {
			t.Errorf("%s: accepted (%v)", name, errs)
		}
	}
}

func TestADeclarationMadeTwiceIsDeclaredByNone(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.yaml", "teams:\n  - name: Platform team\n    slackChannel: C0123456789\nmodels:\n  - name: online-shop\n    owner: Platform team\n")
	write("b.yml", "teams:\n  - name: platform TEAM\n    emailMembers: true\nmodels:\n  - name: online-shop\n    tenant: Contoso\n    owner: Platform team\n")
	write("broken.yaml", "models: [")
	write("note.txt", "not a settings file")
	l, err := ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Entries.Teams) != 0 || len(l.Entries.Models) != 2 {
		t.Errorf("entries: %d teams, %d models", len(l.Entries.Teams), len(l.Entries.Models))
	}
	var msgs []string
	for _, e := range l.Errors {
		msgs = append(msgs, e.Error())
	}
	all := strings.Join(msgs, "\n")
	if strings.Count(all, "declared more than once") != 2 || !strings.Contains(all, "broken.yaml") {
		t.Errorf("errors:\n%s", all)
	}
}

func TestATeamsDefaultModelsAreResolvedInOrderAndTheOnesNotListedYetAreNotes(t *testing.T) {
	p := Resolve(parse(t, "teams:\n  - name: Platform team\n    defaultModels: [testdata-demo, not-yet, online-shop]\n"), inputs())
	tp := p.Teams["2"]
	if tp == nil || tp.DefaultModels == nil || strings.Join(*tp.DefaultModels, ",") != "custom/testdata-demo,custom/online-shop" {
		t.Fatalf("plan: %+v", tp)
	}
	if !strings.Contains(notes(p), "not-yet") {
		t.Errorf("notes: %q", notes(p))
	}
	// None declared: none set
	if p := Resolve(parse(t, "teams:\n  - name: Platform team\n    slackChannel: C0123456789\n"), inputs()); p.Teams["2"].DefaultModels != nil {
		t.Errorf("not declared, not set: %+v", p.Teams["2"])
	}
}
