package operations

import (
	"encoding/json"
	"testing"
)

// A stored document of each kind reads into its type and writes back as the same bytes: the types' JSON is the
// state's format (docs/contributing/design/state-layout.md), and a change to it is a change to every stored document.
func TestStoredDocumentsRoundTrip(t *testing.T) {
	const change = `{"by":"ana","at":"2026-11-01T10:00:00Z","what":"notifications on"}`
	docs := map[string]struct {
		json string
		into func() any
	}{
		"model": {
			`{"alertsSource":"grafana","missingSince":"2026-11-02T08:30:00Z","owner":"1",` +
				`"subscriptions":{"2":{"kind":"following","entities":null,"all":true,"filter":"unhealthy","channel":"19:o@thread.tacv2","at":"2026-11-01T10:00:00Z"},` +
				`"3":{"kind":"assigned","entities":["web"]}},"notifications":true,"lastChange":` + change + `,"ownerChange":` + change + `}`,
			func() any { return &Model{} },
		},
		"team": {
			`{"defaultModels":["custom/shop"],"channel":"19:a@thread.tacv2","workflow":"sealed:v1:abc","contactPoint":"ops",` +
				`"email":["a@example.com","b@example.com"],"emailMembers":false,"lastChange":` + change + `}`,
			func() any { return &Team{} },
		},
		"catalog": {
			`{"types":[{"type":"web","name":"Web app","icon":"globe"},{"type":"old","hidden":true}],"lastChange":` + change + `}`,
			func() any { return &Catalog{} },
		},
		"empty catalog": {`{}`, func() any { return &Catalog{} }},
		"tenant":        {`{"name":"AWS production","lastChange":` + change + `}`, func() any { return &Tenant{} }},
		"team shown": {
			`{"defaultModels":["custom/shop"],"channel":"19:a@thread.tacv2","workflowSet":true,"workflowState":"unreadable",` +
				`"contactPoint":"ops","contactPointMissing":true,"email":["a@example.com"],"emailMembers":false,"lastChange":` + change + `}`,
			func() any { return &TeamShown{} },
		},
		"empty model": {`{}`, func() any { return &Model{} }},
		"empty team":  {`{}`, func() any { return &Team{} }},
	}
	for name, d := range docs {
		t.Run(name, func(t *testing.T) {
			v := d.into()
			if err := json.Unmarshal([]byte(d.json), v); err != nil {
				t.Fatal(err)
			}
			got, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != d.json {
				t.Errorf("round trip:\n got %s\nwant %s", got, d.json)
			}
		})
	}
}

// GET /operations answers the teams without their Workflow links.
func TestShownHidesTheLinks(t *testing.T) {
	o := Ops{Teams: map[string]Team{"1": {Channel: "19:a@thread.tacv2", Workflow: "plain-link"}}}
	b, err := json.Marshal(o.Shown())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"teams":{"1":{"channel":"19:a@thread.tacv2","workflowSet":true,"workflowState":"plain","emailMembers":true}}}`
	if string(b) != want {
		t.Errorf("shown:\n got %s\nwant %s", b, want)
	}
}
