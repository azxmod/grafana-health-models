//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams/teamsfake"
	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card/cardtest"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

const (
	appResources = "/api/plugins/azxmod-healthmodels-app/resources/"
	appSettings  = "/api/plugins/azxmod-healthmodels-app/settings"
	// testModel is a custom model of the checkout (stack/models/custom/testdata-demo.yaml): no Azure needed
	testModel = "custom/testdata-demo"
	// dbFile is the plugin's SQLite database in the container (GRAFANA_DB_PATH of the compose file)
	dbFile = "/var/lib/grafana/healthmodels.db"
)

// env is the Grafana of this checkout or worktree and its fake chat channel, from the environment or the repo's .env
// (GRAFANA_PORT, GRAFANA_INSTANCE, FAKECHAT_PORT).
type env struct {
	t         *testing.T
	base      string // Grafana
	container string
	fake      string // the fake chat channel
	run       string // makes this run's cards its own
	// teams are the run's Grafana teams (setupTeams); the first owns the test model, the other two are subscribed (Assigned) to an entity
	teams []e2eTeam
}

func newEnv(t *testing.T) *env {
	t.Helper()
	vals := map[string]string{}
	if b, err := os.ReadFile(filepath.Join("..", "..", ".env")); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if k, v, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(strings.TrimSpace(k), "#") {
				vals[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"`)
			}
		}
	}
	get := func(k, def string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		if v := vals[k]; v != "" {
			return v
		}
		return def
	}
	e := &env{t: t, run: fmt.Sprint(time.Now().UnixMilli()),
		base:      "http://localhost:" + get("GRAFANA_PORT", "3000"),
		container: "grafana-health-models" + get("GRAFANA_INSTANCE", ""),
		fake:      "http://localhost:" + get("FAKECHAT_PORT", "9199")}
	if get("GRAFANA_TEAMS_FAKE", "") == "" {
		t.Skip("this Grafana posts to Teams, not to the fake chat channel: set GRAFANA_TEAMS_FAKE=1 in .env and ./scripts/dev/start.sh")
	}
	e.setupTeams()
	return e
}

// do is a request to Grafana as admin; the body is JSON unless form is set.
func (e *env) do(method, path string, body any, form url.Values) (int, []byte, error) {
	var rd io.Reader
	ct, header := "", ""
	switch {
	case form != nil:
		rd, ct = strings.NewReader(form.Encode()), "application/x-www-form-urlencoded"
		header = "1" // the header Grafana's frontend adds, which the form resources require
	case body != nil:
		b, _ := json.Marshal(body)
		rd, ct = bytes.NewReader(b), "application/json"
	}
	req, err := http.NewRequest(method, e.base+path, rd)
	if err != nil {
		return 0, nil, err
	}
	req.SetBasicAuth("admin", "admin")
	if header != "" {
		req.Header.Set("X-Grafana-Org-Id", header)
	}
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	resp, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b, nil
}

// retry calls f until it reports done or the time is up, as Grafana sends a notification again.
func retry(within time.Duration, f func() (done bool)) bool {
	deadline := time.Now().Add(within)
	for {
		if f() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// ok prints a step's result; a failed step fails the scenario but the rest of it still runs.
func (e *env) ok(cond bool, step string, args ...any) bool {
	e.t.Helper()
	if cond {
		e.t.Logf("  ok    %s", step)
	} else {
		e.t.Errorf("  FAIL  %s %s", step, fmt.Sprint(args...))
	}
	return cond
}

// must is ok that stops the scenario: the rest of it can't tell anything.
func (e *env) must(cond bool, step string, args ...any) {
	e.t.Helper()
	if !e.ok(cond, step, args...) {
		e.t.FailNow()
	}
}

// alert is one Grafana alert the way the app's rule labels it (cardtest, which tools/card posts too), a test card of
// its own.
func (e *env) alert(entity, status, state string) card.Payload {
	return cardtest.Build(cardtest.Spec{
		Kind: status, Entity: entity, State: state, GrafanaAlert: true, NoAzureLinks: true, GrafanaURL: e.base,
		ModelID: testModel, Model: "testdata-demo", Commitment: "TEST · " + entity, Severity: "Sev2", Description: "End-to-end test",
	})
}

// group is entity's test card's group as its records keep it: the test model's owner's (card.TeamGroup).
func (e *env) group(entity string) string {
	return card.TeamGroup(e.teams[0].id, card.GroupKey(e.alert(entity, "firing", "Unhealthy")))
}

// notify sends the notification like Grafana's webhook contact point, again while the app is not up or busy.
func (e *env) notify(p card.Payload) {
	e.t.Helper()
	var last string
	done := retry(2*time.Minute, func() bool {
		code, body, err := e.do(http.MethodPost, appResources+"notify", p, nil)
		if err != nil {
			last = err.Error()
			return false
		}
		last = fmt.Sprintf("HTTP %d %.200s", code, body)
		return code >= 200 && code < 300
	})
	e.must(done, "notification accepted", last)
}

// activities are the calls the fake channel received for entity's card, oldest first.
func (e *env) activities(entity string) []teamsfake.Record {
	e.t.Helper()
	resp, err := http.Get(e.fake + "/_fake/activities")
	if err != nil {
		e.t.Fatalf("the fake chat channel at %s isn't reachable (docker compose up -d fakechat): %v", e.fake, err)
	}
	defer resp.Body.Close()
	var all []teamsfake.Record
	if err := json.NewDecoder(resp.Body).Decode(&all); err != nil {
		e.t.Fatal(err)
	}
	var out []teamsfake.Record
	for _, r := range all {
		if strings.Contains(string(r.Activity), "TEST · "+entity) {
			out = append(out, r)
		}
	}
	return out
}

// kinds is the sequence of call kinds ("post update") of recs.
func kinds(recs []teamsfake.Record) string {
	var k []string
	for _, r := range recs {
		k = append(k, r.Kind)
	}
	return strings.Join(k, " ")
}

// withDB copies the plugin's database out of the container (docker cp) and opens the copy; fn works on it. With write
// the copy goes back into the container afterwards (readable by Grafana's user): only while the plugin isn't writing, or
// for a change that doesn't matter next to its writes.
func (e *env) withDB(write bool, fn func(d *db.DB)) {
	e.t.Helper()
	path := filepath.Join(e.t.TempDir(), db.SQLiteFile)
	// The database is in WAL mode: what the plugin wrote and has not checkpointed is in the -wal file, so the copy
	// takes all three (a file that isn't there is fine).
	for i, suffix := range []string{"", "-wal", "-shm"} {
		if out, err := exec.Command("docker", "cp", e.container+":"+dbFile+suffix, path+suffix).CombinedOutput(); err != nil && i == 0 {
			e.t.Fatalf("docker cp out of %s: %v\n%s", e.container, err, out)
		}
	}
	d, err := db.Open(context.Background(), db.Config{SQLitePath: path})
	e.must(err == nil, "the database copy opened", err)
	fn(d)
	if write { // everything goes into the one file, so the container's own -wal and -shm can go
		_, err := d.SQL().Exec("PRAGMA wal_checkpoint(TRUNCATE)")
		e.must(err == nil, "the database copy checkpointed", err)
	}
	e.must(d.Close() == nil, "the database copy closed")
	if !write {
		return
	}
	// (the container may be stopped, so the files go through a container of their own on its volumes)
	if out, err := exec.Command("docker", "run", "--rm", "--volumes-from", e.container, "alpine:3.20", "rm", "-f", dbFile+"-wal", dbFile+"-shm").CombinedOutput(); err != nil {
		e.t.Fatalf("removing the container's WAL files: %v\n%s", err, out)
	}
	e.must(os.Chmod(path, 0o666) == nil, "the database copy readable")
	if out, err := exec.Command("docker", "cp", path, e.container+":"+dbFile).CombinedOutput(); err != nil {
		e.t.Fatalf("docker cp in: %v\n%s", err, out)
	}
}

// stateStore is the state as the container's database holds it now (a copy, read once).
func (e *env) stateStore() *state.Store {
	e.t.Helper()
	var st *state.Store
	e.withDB(false, func(d *db.DB) { st = state.OpenUnlocked(state.Use(d)) })
	return st
}

// section reads the documents of one record kind of the state in the container: cards, intents, mutes, windows, or
// held (what mutes and windows hold back, which sits in the mutes' documents as "hold"). By the documents' keys, each
// the document's own JSON.
func (e *env) section(name string) map[string]map[string]any {
	e.t.Helper()
	kind := map[string]string{"cards": state.KindCard, "intents": state.KindIntent, "mutes": state.KindMute,
		"windows": state.KindWindow, "held": state.KindMute}[name]
	out := map[string]map[string]any{}
	for _, d := range e.stateStore().List(kind) {
		var v map[string]any
		if err := d.Decode(&v); err != nil {
			e.t.Fatal(err)
		}
		switch hold, has := v["hold"].(map[string]any); {
		case name == "held" && has:
			out[d.Key] = hold
		case name == "held":
		case name == "mutes" && v["holdOnly"] == true:
		default:
			out[d.Key] = v
		}
	}
	return out
}

// stateText is the documents of a kind in the container's database, one after the other.
func (e *env) stateText(kind string) string {
	e.t.Helper()
	var out strings.Builder
	for _, d := range e.stateStore().List(kind) {
		out.Write(d.Data)
		out.WriteByte('\n')
	}
	return out.String()
}

// editStateDoc changes a document of the stopped container's database: edit gets its JSON.
func (e *env) editStateDoc(kind, key string, edit func(doc map[string]any)) {
	e.t.Helper()
	e.withDB(true, func(d *db.DB) {
		st := state.OpenUnlocked(state.Use(d))
		var doc map[string]any
		_, ok, err := st.Get(kind, key, &doc)
		e.must(err == nil && ok, "the state document read", kind, key, err)
		edit(doc)
		_, err = st.Put(kind, key, doc, state.Any)
		e.must(err == nil, "the state document written", kind, key, err)
	})
}

// holding is whether the running instance holds the state (GET operations → state.holding).
func (e *env) holding() bool {
	code, body, err := e.do(http.MethodGet, appResources+"operations", nil, nil)
	if err != nil || code != http.StatusOK {
		return false
	}
	var r struct {
		State struct {
			Holding bool `json:"holding"`
		} `json:"state"`
	}
	return json.Unmarshal(body, &r) == nil && r.State.Holding
}

func (e *env) waitHolding(step string) {
	e.t.Helper()
	e.must(retry(90*time.Second, e.holding), step)
}

// restart restarts Grafana's container and waits until the app holds the state again.
func (e *env) restart() time.Duration {
	e.t.Helper()
	start := time.Now()
	if out, err := exec.Command("docker", "restart", e.container).CombinedOutput(); err != nil {
		e.t.Fatalf("docker restart %s: %v\n%s", e.container, err, out)
	}
	e.waitHolding("Grafana restarted, the app holds the state")
	return time.Since(start)
}

func (e *env) resetFake() {
	e.t.Helper()
	req, _ := http.NewRequest(http.MethodDelete, e.fake+"/_fake/activities", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("the fake chat channel at %s isn't reachable: %v", e.fake, err)
	}
	resp.Body.Close()
}
