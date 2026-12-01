package diagnostics

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams"
	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/dbsetup"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// diagFixture is an App with the models' status, a database and the operations the lines read.
type diagFixture struct {
	a   *API
	d   *db.DB
	now time.Time
	// reads counts the datasource's model queries by type
	reads map[string]int
}

const (
	modelOwned   = "custom/owned"
	modelNoOwner = "custom/no-owner"
)

func statusFrame(rows ...[4]string) []frames.Frame {
	f := frames.Frame{Name: "modelStatus", Cols: map[string][]any{}}
	for _, r := range rows {
		f.Cols["Model"] = append(f.Cols["Model"], r[0])
		f.Cols["id"] = append(f.Cols["id"], r[1])
		f.Cols["Type"] = append(f.Cols["Type"], r[2])
		f.Cols["Error"] = append(f.Cols["Error"], r[3])
	}
	return []frames.Frame{f}
}

func listFrame(rows ...[4]string) []frames.Frame {
	f := frames.Frame{Name: "options", Cols: map[string][]any{}}
	for _, r := range rows {
		if r[1] == "" {
			continue
		}
		f.Cols["text"] = append(f.Cols["text"], r[0])
		f.Cols["name"] = append(f.Cols["name"], r[0])
		f.Cols["value"] = append(f.Cols["value"], r[1])
		f.Cols["description"] = append(f.Cols["description"], r[2])
	}
	return []frames.Frame{f}
}

func newDiagFixture(t *testing.T) *diagFixture {
	t.Helper()
	d := dbtest.DB(t)
	f := &diagFixture{d: d, reads: map[string]int{}}
	var names audit.Names
	acc := access.New(nil)
	ops := operations.New(state.OpenUnlocked(state.Use(dbtest.DB(t))), nil)
	a := New(Deps{
		Ops:         ops,
		State:       state.OpenUnlocked(state.Use(dbtest.DB(t))),
		Database:    dbsetup.Opened(d),
		FlapChanges: 6,
		TeamName:    func(ctx context.Context, id string) string { return names.Team(ctx, acc, id) },
	})
	// Every read is made anew, except in the test of the cache
	a.diag.ttl = -1
	rows := [][4]string{
		{"Owned", modelOwned, "custom", ""},
		{"No owner", modelNoOwner, "custom", ""},
		{"bad.yaml", "", "custom", "line 3: unknown field\nline 9: no signals"},
		{"Azure Monitor", "", "", "403 Forbidden"},
	}
	a.Frames = func(_ context.Context, queryType string) ([]frames.Frame, error) {
		f.reads[queryType]++
		if queryType == "modelList" {
			return listFrame(rows...), nil
		}
		return statusFrame(rows...), nil
	}
	yes := true
	_, err := ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Teams = map[string]operations.Team{"7": {}, "8": {Channel: "channel"}}
		cur.Models = map[string]operations.Model{
			// the owner has no channel; an Assigned team without one, a Following team without one
			modelOwned: {Model: ownership.Model{Owner: "7", Notifications: &yes, Subscriptions: map[string]ownership.Subscription{
				"9":  {Kind: ownership.KindAssigned, Entities: []string{"web"}},
				"10": {Kind: ownership.KindFollowing, All: true},
				"8":  {Kind: ownership.KindAssigned, Entities: []string{"db"}},
			}}},
		}
		return cur, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// With nanoseconds on every platform: the database keeps microseconds, as the lines say
	f.a, f.now = a, time.Now().Truncate(time.Second).Add(777*time.Nanosecond)
	return f
}

func (f *diagFixture) get(t *testing.T, role, query string) diagReply {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/diagnostics"+query, nil)
	r = r.WithContext(backend.WithUser(r.Context(), &backend.User{Role: role}))
	w := httptest.NewRecorder()
	f.a.HandleDiagnostics(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	var rep diagReply
	if err := json.Unmarshal(w.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	return rep
}

func lineIDs(lines []diagLine) []string {
	var out []string
	for _, l := range lines {
		out = append(out, l.ID)
	}
	return out
}

func has(t *testing.T, lines []diagLine, id string) diagLine {
	t.Helper()
	for _, l := range lines {
		if l.ID == id {
			return l
		}
	}
	t.Fatalf("no line %q in %v", id, lineIDs(lines))
	return diagLine{}
}

// A model without an owner is a warning when it has a commitment (its failures notify nobody); a root entity's
// objective doesn't count.
func TestNoOwnerWithACommitmentIsAWarning(t *testing.T) {
	obj := 99.5
	for name, tc := range map[string]struct {
		entities []string
		want     string
	}{
		"only the root has an objective": {[]string{"no-owner"}, sevInfo},
		"with a commitment":              {[]string{"no-owner", "checkout"}, sevWarning},
	} {
		f := newDiagFixture(t)
		now := time.Now()
		var seen []db.Entity
		for _, id := range tc.entities {
			seen = append(seen, db.Entity{Model: modelNoOwner, ID: id, Objective: &obj, FirstSeen: now, LastSeen: now})
		}
		if err := f.d.SeenEntities(context.Background(), seen); err != nil {
			t.Fatal(err)
		}
		l := has(t, f.get(t, "Editor", "").Lines, "no-owner-"+modelNoOwner)
		if l.Severity != tc.want || (tc.want == sevWarning) != strings.Contains(l.What, "notify nobody") {
			t.Errorf("%s: %+v", name, l)
		}
	}
}

func TestDiagnosticsModelsLines(t *testing.T) {
	f := newDiagFixture(t)
	rep := f.get(t, "Editor", "")
	if l := has(t, rep.Lines, "no-owner-"+modelNoOwner); l.Area != areaModels || l.Severity != sevInfo || l.Link.Kind != "model-settings" || l.ModelName != "No owner" {
		t.Errorf("no owner: %+v", l)
	}
	if got := lineIDs(rep.Lines); slices.Contains(got, "no-owner-"+modelOwned) {
		t.Errorf("a model with an owner has no-owner line: %v", got)
	}
	if l := has(t, rep.Lines, "act-no-channel-"+modelOwned+"-9"); l.Severity != sevWarning || l.What == "" {
		t.Errorf("act without channel: %+v", l)
	}
	has(t, rep.Lines, "follow-no-channel-"+modelOwned+"-10")
	if l := has(t, rep.Lines, "owner-no-channel-"+modelOwned); l.Severity != sevError {
		t.Errorf("owner without channel: %+v", l)
	}
	if got := lineIDs(rep.Lines); slices.Contains(got, "act-no-channel-"+modelOwned+"-8") {
		t.Errorf("a team with a channel is flagged: %v", got)
	}
	// a team Grafana no longer has (deleted, not yet pruned) says nothing about its channel
	f.a.TeamGone = func(_ context.Context, id string) bool { return id == "9" }
	if got := lineIDs(f.get(t, "Editor", "").Lines); slices.Contains(got, "act-no-channel-"+modelOwned+"-9") ||
		!slices.Contains(got, "follow-no-channel-"+modelOwned+"-10") {
		t.Errorf("a deleted team's line: %v", got)
	}
	f.a.TeamGone = nil
	// a definition that doesn't validate: all its errors, named after the file; a source that can't be listed
	if l := has(t, rep.Lines, "definition-bad.yaml"); l.Severity != sevError || l.ModelName != "bad.yaml" ||
		l.What != "A model definition doesn't validate: line 3: unknown field; line 9: no signals" {
		t.Errorf("definition: %+v", l)
	}
	if l := has(t, rep.Lines, "definition-Azure Monitor"); l.What != "The models of Azure Monitor can't be listed: 403 Forbidden" {
		t.Errorf("source: %+v", l)
	}
}

func TestDiagnosticsErrorsFirst(t *testing.T) {
	rep := newDiagFixture(t).get(t, "Editor", "")
	rank := map[string]int{sevCritical: -1, sevError: 0, sevWarning: 1, sevInfo: 2}
	for i := 1; i < len(rep.Lines); i++ {
		if rank[rep.Lines[i-1].Severity] > rank[rep.Lines[i].Severity] {
			t.Fatalf("not sorted: %v", rep.Lines)
		}
	}
}

func TestDiagnosticsFlappingAndUnknownFromTheRecord(t *testing.T) {
	f := newDiagFixture(t)
	ctx := context.Background()
	now := f.now
	var ts []db.Transition
	for i := range 7 {
		prev, next := db.Healthy, db.Unhealthy
		if i%2 == 1 {
			prev, next = next, prev
		}
		ts = append(ts, db.Transition{Model: modelOwned, Entity: "web", At: now.Add(-time.Duration(i+1) * 3 * time.Minute), Previous: prev, New: next})
	}
	// Unknown for an hour, and one that turned Unknown a minute ago
	ts = append(ts,
		db.Transition{Model: modelOwned, Entity: "db", At: now.Add(-time.Hour), Previous: db.Healthy, New: db.Unknown},
		db.Transition{Model: modelOwned, Entity: "cache", At: now.Add(-time.Minute), Previous: db.Healthy, New: db.Unknown})
	if err := f.d.RecordTransitions(ctx, ts); err != nil {
		t.Fatal(err)
	}
	if err := f.d.RecordSignalPoints(ctx, []db.SignalPoint{
		{Model: modelOwned, Entity: "db", Signal: "latency", At: now.Add(-2 * time.Hour), State: db.Unknown},
	}); err != nil {
		t.Fatal(err)
	}
	// "gone" was last seen long ago: its state isn't reported
	seen := []db.Entity{
		{Model: modelOwned, ID: "web", DisplayName: "Web", FirstSeen: now.Add(-24 * time.Hour), LastSeen: now},
		{Model: modelOwned, ID: "db", DisplayName: "Database", FirstSeen: now.Add(-24 * time.Hour), LastSeen: now},
		{Model: modelOwned, ID: "cache", FirstSeen: now.Add(-24 * time.Hour), LastSeen: now},
		{Model: modelOwned, ID: "gone", FirstSeen: now.Add(-24 * time.Hour), LastSeen: now.Add(-3 * time.Hour)},
	}
	if err := f.d.SeenEntities(ctx, seen); err != nil {
		t.Fatal(err)
	}
	_ = f.d.RecordTransitions(ctx, []db.Transition{{Model: modelOwned, Entity: "gone", At: now.Add(-5 * time.Hour), Previous: db.Healthy, New: db.Unknown}})

	rep := f.get(t, "Viewer", "?model="+modelOwned)
	fl := has(t, rep.Lines, "flapping-"+modelOwned+"-web")
	// the first of the 7 changes, 21 minutes back, is where it began
	if fl.Count != 7 || fl.Entity != "Web" || fl.ModelName != "Owned" || fl.Severity != sevWarning || fl.Since.Before(now.Add(-22*time.Minute)) || fl.Since.After(now.Add(-20*time.Minute)) {
		t.Errorf("flapping: %+v", fl)
	}
	if u := has(t, rep.Lines, "unknown-"+modelOwned+"-db"); u.Entity != "Database" || u.Since.IsZero() {
		t.Errorf("unknown: %+v", u)
	}
	// A time in a sentence is a token and its moment, for the page to write in the viewer's zone, never a server-side clock
	if !strings.Contains(fl.What, "(the last at {at:time})") || fl.At.IsZero() {
		t.Errorf("flapping sentence: %q at %v", fl.What, fl.At)
	}
	if u := has(t, rep.Lines, "unknown-"+modelOwned+"-db"); !strings.Contains(u.What, "since {at:datetime}:") || !u.At.Equal(u.Since) {
		t.Errorf("unknown sentence: %q at %v", u.What, u.At)
	}
	has(t, rep.Lines, "signal-"+modelOwned+"-db-latency")
	got := lineIDs(rep.Lines)
	for _, no := range []string{"unknown-" + modelOwned + "-cache", "unknown-" + modelOwned + "-gone"} {
		if slices.Contains(got, no) {
			t.Errorf("unexpected %s in %v", no, got)
		}
	}
	// a higher limit: 7 changes is not flapping at 8
	f.a.FlapChanges = 8
	if got := lineIDs(f.get(t, "Viewer", "?model="+modelOwned).Lines); slices.Contains(got, "flapping-"+modelOwned+"-web") {
		t.Errorf("flapping at a limit of 8: %v", got)
	}
}

func TestDiagnosticsOneModelAndWhoSeesWhat(t *testing.T) {
	f := newDiagFixture(t)
	// the whole page for an Editor has Plugin lines; a Viewer has the Models lines only
	ed := f.get(t, "Editor", "")
	if ed.Restricted || ed.FlapChanges != 6 {
		t.Errorf("editor: %+v", ed)
	}
	vw := f.get(t, "Viewer", "")
	if !vw.Restricted {
		t.Error("a Viewer's reply isn't marked restricted")
	}
	for _, l := range vw.Lines {
		if l.Area != areaModels && l.Area != areaEntities {
			t.Errorf("a Viewer got a %s line: %+v", l.Area, l)
		}
	}
	// one model: only its lines, from any role, no Plugin lines
	one := f.get(t, "Editor", "?model="+modelNoOwner)
	if len(one.Lines) != 1 || one.Lines[0].ID != "no-owner-"+modelNoOwner {
		t.Errorf("one model: %v", lineIDs(one.Lines))
	}
	// an unreadable model status is a problem, not a failure of the page
	f.a.Frames = func(context.Context, string) ([]frames.Frame, error) {
		return nil, errors.New("datasource down at 10.0.0.5")
	}
	bad := f.get(t, "Viewer", "")
	if len(bad.Problems) != 1 || bad.Lines == nil || strings.Contains(bad.Problems[0], "10.0.0.5") {
		t.Errorf("problems %v lines %v", bad.Problems, bad.Lines)
	}
	if ed := f.get(t, "Editor", ""); len(ed.Problems) != 1 || !strings.Contains(ed.Problems[0], "10.0.0.5") {
		t.Errorf("an Editor's problems: %v", ed.Problems)
	}
}

func TestDiagnosticsPluginLines(t *testing.T) {
	f := newDiagFixture(t)
	// the history copy of a model fails: the error, how often and since when
	failure := db.RecorderFailure{Since: f.now, At: f.now, Rounds: 1, Read: true, Error: "429 Too Many Requests"}
	f.a.Failing = func() map[string]db.RecorderFailure { return map[string]db.RecorderFailure{modelOwned: failure} }
	// the history goes back far past its retention: it isn't pruned
	old := f.now.Add(-60 * 24 * time.Hour).Truncate(time.Microsecond)
	_ = f.d.RecordTransitions(context.Background(), []db.Transition{{Model: "m", Entity: "e", At: old, Previous: db.Healthy, New: db.Degraded}})
	f.a.Retention = 30 * 24 * time.Hour

	lines := f.get(t, "Editor", "").Lines
	// the read of the model is on the model's lines (everyone sees it, an Editor with the reason), not the plugin's
	l := has(t, lines, "read-"+modelOwned)
	if l.Area != areaModels || l.Severity != sevWarning || l.Count != 1 || l.ModelName != "Owned" || l.Since.IsZero() || !strings.Contains(l.What, "429") {
		t.Errorf("read: %+v", l)
	}
	if v := has(t, f.get(t, "Viewer", "").Lines, "read-"+modelOwned); strings.Contains(v.What, "429") {
		t.Errorf("a Viewer reads the error: %q", v.What)
	}
	if r := has(t, lines, "history-retention"); r.Area != areaPlugin || !r.Since.Equal(old.UTC()) {
		t.Errorf("retention: %+v", r)
	}
	// within its retention: no line
	f.a.Retention = 90 * 24 * time.Hour
	if got := lineIDs(f.get(t, "Editor", "").Lines); slices.Contains(got, "history-retention") {
		t.Errorf("retention line within the retention: %v", got)
	}
}

// A Viewer sees what is wrong with a model, not the errors' text (it can name hosts and files).
func TestDiagnosticsHidesErrorTextFromViewers(t *testing.T) {
	f := newDiagFixture(t)
	vw := f.get(t, "Viewer", "")
	l := has(t, vw.Lines, "definition-bad.yaml")
	if strings.Contains(l.What, "unknown field") || !strings.Contains(l.What, "doesn't validate") {
		t.Errorf("viewer: %q", l.What)
	}
	if l := has(t, vw.Lines, "definition-Azure Monitor"); strings.Contains(l.What, "403") {
		t.Errorf("viewer: %q", l.What)
	}
	if l := has(t, f.get(t, "Admin", "").Lines, "definition-bad.yaml"); !strings.Contains(l.What, "unknown field") {
		t.Errorf("admin: %q", l.What)
	}
}

// The status of every model is read once for the page and the drawers that ask within diagTTL; one model's page
// doesn't read the status of all of them, and the Viewers' and Editors' replies are kept apart.
func TestDiagnosticsKeepsTheLinesForAWhile(t *testing.T) {
	f := newDiagFixture(t)
	f.a.diag.ttl = 0 // the default
	f.get(t, "Editor", "")
	f.get(t, "Editor", "")
	f.get(t, "Admin", "")
	if f.reads["modelStatus"] != 1 {
		t.Errorf("the status was read %d times for three reads", f.reads["modelStatus"])
	}
	vw := f.get(t, "Viewer", "")
	if !vw.Restricted || f.reads["modelStatus"] != 1 {
		t.Errorf("the Viewer's reply was the Editor's, or read the status again: %+v %v", vw.Restricted, f.reads)
	}
	// a reply older than the time to live is made anew
	f.a.diag.mu.Lock()
	f.a.diag.ttl = time.Nanosecond
	f.a.diag.mu.Unlock()
	time.Sleep(2 * time.Millisecond)
	f.get(t, "Editor", "")
	if f.reads["modelStatus"] != 2 {
		t.Errorf("an old reply was kept: %v", f.reads)
	}
}

func TestDiagnosticsOfOneModelReadsTheListNotTheStatus(t *testing.T) {
	f := newDiagFixture(t)
	f.a.diag.ttl = 0
	one := f.get(t, "Editor", "?model="+modelNoOwner)
	if f.reads["modelStatus"] != 0 || f.reads["modelList"] != 1 {
		t.Errorf("reads: %v", f.reads)
	}
	if l := has(t, one.Lines, "no-owner-"+modelNoOwner); l.ModelName != "No owner" {
		t.Errorf("the name comes from the list: %+v", l)
	}
	// with the status kept (the page was read), the drawer uses it
	f.get(t, "Editor", "")
	f.get(t, "Editor", "?model="+modelOwned)
	if f.reads["modelStatus"] != 1 || f.reads["modelList"] != 1 {
		t.Errorf("reads: %v", f.reads)
	}
}

// Without a database, or with one whose settings were refused, the page answers with the lines that need none.
func TestDiagnosticsWithoutADatabase(t *testing.T) {
	for name, database := range map[string]*dbsetup.Database{
		"none":    nil,
		"refused": dbsetup.Refused(errors.New("the engine oracle is unknown")),
	} {
		t.Run(name, func(t *testing.T) {
			f := newDiagFixture(t)
			f.a.Database = database
			f.a.State = state.Open(state.Source{Key: "none", DB: func() (*db.DB, error) { return nil, errors.New("no database configured") }})
			f.a.Retention = time.Hour
			rep := f.get(t, "Editor", "")
			if l := has(t, rep.Lines, "no-database"); l.Severity != sevCritical || !strings.Contains(l.What, "No database: no database configured") {
				t.Errorf("the no-database line: %+v", l)
			}
			has(t, rep.Lines, "no-owner-"+modelNoOwner)
			for _, l := range rep.Lines {
				if l.Severity == sevError && l.ID == "database" && name == "none" {
					t.Errorf("a database error for no database: %+v", l)
				}
			}
			f.get(t, "Viewer", "?model="+modelOwned)
		})
	}
}

// The bot's sign-in is the last check, not a request to Entra on each read.
func TestDiagnosticsReusesTheBotsLastCheck(t *testing.T) {
	f := newDiagFixture(t)
	// a bot that would panic if asked to sign in
	f.a.Posters = map[string]card.Poster{card.KindTeams: teams.BotChannel{Bot: &teams.Bot{}}}
	f.a.botSeen, f.a.botAt = &botCheck{Message: "AADSTS7000222: expired"}, time.Now()
	l := has(t, f.get(t, "Editor", "").Lines, "bot-signin")
	if l.Area != areaPlugin || l.Severity != sevError || !strings.Contains(l.What, "AADSTS7000222") {
		t.Errorf("bot: %+v", l)
	}
	// a good check is no line
	f.a.botSeen = &botCheck{OK: true}
	if got := lineIDs(f.get(t, "Editor", "").Lines); slices.Contains(got, "bot-signin") {
		t.Errorf("a signed-in bot has a line: %v", got)
	}
}

// The names come from the status or the list; an ID, which is opaque, is never taken apart.
func TestModelNameOfNeverParsesTheID(t *testing.T) {
	rows := []statusRow{{id: "/subscriptions/x/healthmodels/Shop", name: "Shop"}}
	if got := modelNameOf(rows, "/SUBSCRIPTIONS/x/healthmodels/shop"); got != "Shop" {
		t.Errorf("name = %q", got)
	}
	if got := modelNameOf(rows, "/subscriptions/x/healthmodels/other"); got != "/subscriptions/x/healthmodels/other" {
		t.Errorf("an unlisted model is its ID, got %q", got)
	}
}

// An entity alerting now (an open incident) that no team receives is a Warning line in Entities, from the stored incidents
// alone; one a team with a channel acts on, an ended incident, and a model with no team at all have none.
func TestAnAlertingEntityNobodyReceivesIsALine(t *testing.T) {
	f := newDiagFixture(t)
	ctx := context.Background()
	fired := f.now.Add(-time.Hour)
	for _, in := range []struct{ model, entity string }{{modelOwned, "web"}, {modelOwned, "db"}, {modelOwned, "gone"}, {modelNoOwner, "web"}} {
		if _, err := f.d.IncidentNumber(ctx, in.model, in.entity, fired); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.d.EndIncident(ctx, modelOwned, "gone", fired, fired.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	got := f.get(t, "Editor", "").Lines
	l := has(t, got, "gap-"+modelOwned+"-web")
	if l.Severity != sevWarning || l.Area != areaEntities || l.Entity != "web" || !strings.Contains(l.What, "nobody receives") {
		t.Errorf("gap line: %+v", l)
	}
	for _, id := range lineIDs(got) {
		if id == "gap-"+modelOwned+"-db" || id == "gap-"+modelOwned+"-gone" || id == "gap-"+modelNoOwner+"-web" {
			t.Errorf("unexpected line %s in %v", id, lineIDs(got))
		}
	}
}
