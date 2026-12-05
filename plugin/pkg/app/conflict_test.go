package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/features/teamsettings"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/features/models"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// Edits at the same time (docs/contributing/design/state-layout.md): a save names what it changes and the revision it read.

// putRaw is PUT model?id= and the 409 body when there is one.
func (m modelApi) putRaw(login, role, id, body string) (int, models.Reply, reply.ConflictBody) {
	w := httptest.NewRecorder()
	m.a.models.HandlePut(w, as(httptest.NewRequest(http.MethodPut, "/model?id="+url.QueryEscape(id), strings.NewReader(body)), login, role))
	var rep models.Reply
	var c reply.ConflictBody
	_ = json.Unmarshal(w.Body.Bytes(), &rep)
	_ = json.Unmarshal(w.Body.Bytes(), &c)
	return w.Code, rep, c
}

// owned is a model taken by the Application team (1), with its revision.
func (m modelApi) owned() int64 {
	m.t.Helper()
	if code, _ := m.owner("alice", "Viewer", "custom/shop", `{"action":"take","team":"1"}`); code != http.StatusOK {
		m.t.Fatalf("take: %d", code)
	}
	return m.get("alice", "Viewer", "custom/shop").Rev
}

func row(team, entity string) string {
	return fmt.Sprintf(`{"team":%q,"value":{"kind":"assigned","entities":[%q]},"expect":null}`, team, entity)
}

func TestSavesOfDifferentRowsFromOneRevisionBothLand(t *testing.T) {
	m := newModelApi(t)
	rev := m.owned()
	body := func(r string) string { return fmt.Sprintf(`{"rev":%d,"subscription":%s}`, rev, r) }
	if code, _, _ := m.putRaw("alice", "Viewer", "custom/shop", body(row("1", "web"))); code != http.StatusOK {
		t.Fatalf("first row: %d", code)
	}
	// The second page read the same revision: another row, so it lands on top
	code, rep, _ := m.putRaw("alice", "Viewer", "custom/shop", body(row("2", "cache")))
	if code != http.StatusOK || len(rep.Subscriptions) != 2 {
		t.Fatalf("second row from the same revision: %d %+v", code, rep.Subscriptions)
	}
	if rep.Rev <= rev {
		t.Errorf("rev = %d, want it raised from %d", rep.Rev, rev)
	}
}

func TestTwoSavesOfOneRowFromOneRevisionOneConflicts(t *testing.T) {
	m := newModelApi(t)
	rev := m.owned()
	var wg sync.WaitGroup
	var mu sync.Mutex
	codes := map[int]int{}
	var refused reply.ConflictBody
	for _, entity := range []string{"web", "cache"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, _, c := m.putRaw("alice", "Viewer", "custom/shop", fmt.Sprintf(`{"rev":%d,"subscription":%s}`, rev, row("2", entity)))
			mu.Lock()
			defer mu.Unlock()
			codes[code]++
			if code == http.StatusConflict {
				refused = c
			}
		}()
	}
	wg.Wait()
	if codes[http.StatusOK] != 1 || codes[http.StatusConflict] != 1 {
		t.Fatalf("codes = %v; want one saved and one refused", codes)
	}
	if refused.Conflict.Rev <= rev || refused.Conflict.LastChange == nil || refused.Conflict.LastChange.By != "alice" ||
		!strings.Contains(refused.Message, "alice") {
		t.Errorf("the refusal doesn't say who: %+v", refused)
	}
	cur, ok := refused.Conflict.Current.(map[string]any)
	if !ok || len(cur["subscriptions"].(map[string]any)) != 1 {
		t.Errorf("the refusal carries the model as it is now: %+v", refused.Conflict.Current)
	}
}

func TestAStaleSaveOfAFieldIsRefusedAndOfAnotherFieldLands(t *testing.T) {
	m := newModelApi(t)
	rev := m.owned()
	if code, _, _ := m.putRaw("alice", "Viewer", "custom/shop", fmt.Sprintf(`{"rev":%d,"notifications":true,"expect":{"notifications":false}}`, rev)); code != http.StatusOK {
		t.Fatalf("notifications: %d", code)
	}
	// The alerts source, from the old revision: another field, lands
	code, rep, _ := m.putRaw("alice", "Viewer", "custom/shop", fmt.Sprintf(`{"rev":%d,"alertsSource":"grafana","expect":{"alertsSource":"azure"}}`, rev))
	if code != http.StatusOK || rep.Settings.Notifications == nil || !*rep.Settings.Notifications {
		t.Fatalf("another field: %d %+v", code, rep.Settings)
	}
	// Notifications again from the old revision, saying they were off: someone switched them on meanwhile
	code, _, c := m.putRaw("alice", "Viewer", "custom/shop", fmt.Sprintf(`{"rev":%d,"notifications":false,"expect":{"notifications":false}}`, rev))
	if code != http.StatusConflict || c.Conflict.LastChange == nil {
		t.Errorf("the same field: %d %+v", code, c)
	}
	// Without a revision nothing is checked (scripts)
	if code, _, _ := m.putRaw("alice", "Viewer", "custom/shop", `{"notifications":false}`); code != http.StatusOK {
		t.Errorf("no revision: %d", code)
	}
}

func TestAStaleOwnerActionIsRefused(t *testing.T) {
	m := newModelApi(t)
	rev := m.owned()
	// An Admin gives the model to Platform meanwhile; a page that still shows Application removes the owner
	if code, _ := m.owner("root", "Admin", "custom/shop", `{"action":"set","team":"2"}`); code != http.StatusOK {
		t.Fatal(code)
	}
	code, _ := m.owner("root", "Admin", "custom/shop", fmt.Sprintf(`{"action":"release","rev":%d,"expectOwner":"1"}`, rev))
	if code != http.StatusConflict {
		t.Errorf("release of an owner that changed: %d", code)
	}
	if got := m.get("root", "Admin", "custom/shop").Owner; got != "2" {
		t.Errorf("owner = %q, want the Admin's change kept", got)
	}
}

func teamPut(a *App, id, body string) (int, reply.ConflictBody, teamsettings.Reply) {
	w := putTeam(a, id, body)
	var c reply.ConflictBody
	var rep teamsettings.Reply
	_ = json.Unmarshal(w.Body.Bytes(), &c)
	_ = json.Unmarshal(w.Body.Bytes(), &rep)
	return w.Code, c, rep
}

func TestTeamBoxesSaveOneSettingAndRefuseAStaleOne(t *testing.T) {
	m := newModelApi(t)
	a := m.a
	rev := a.teamReplyRev("1")
	if code, _, _ := teamPut(a, "1", fmt.Sprintf(`{"rev":%d,"defaultModels":["custom/shop"],"expect":{"defaultModels":[]}}`, rev)); code != http.StatusOK {
		t.Fatalf("default model: %d", code)
	}
	// The channel box, from the old revision, leaves the default model it never sent
	code, _, rep := teamPut(a, "1", fmt.Sprintf(`{"rev":%d,"channel":"19:n@thread.tacv2","expect":{"channel":"19:a@thread.tacv2"}}`, rev))
	if code != http.StatusOK || rep.Settings == nil || strings.Join(rep.Settings.DefaultModels, ",") != "custom/shop" || rep.Settings.Channel != "19:n@thread.tacv2" {
		t.Fatalf("channel from the old revision: %d %+v", code, rep.Settings)
	}
	code, c, _ := teamPut(a, "1", fmt.Sprintf(`{"rev":%d,"defaultModels":["custom/other"],"expect":{"defaultModels":[]}}`, rev))
	if code != http.StatusConflict || c.Conflict.Rev <= rev {
		t.Errorf("the same setting: %d %+v", code, c)
	}
}

func (a *App) teamReplyRev(id string) int64 { return a.ops.Get().Rev(state.KindTeam, id) }

func TestCatalogRowsMergeAndTheSameRowConflicts(t *testing.T) {
	m := newModelApi(t)
	a := m.a
	vals := map[string]string{"name": "custom"}
	put := func(body string, rev int64) (int, reply.ConflictBody) {
		w := ctReq(a.catalogs.HandlePut, http.MethodPut, fmt.Sprintf("/resource-types/custom?rev=%d", rev), body, "admin", "Admin", vals)
		var c reply.ConflictBody
		_ = json.Unmarshal(w.Body.Bytes(), &c)
		return w.Code, c
	}
	if code, _ := put(`{"types":[{"type":"shop/a","name":"A"}],"base":[]}`, 0); code != http.StatusOK {
		t.Fatalf("first: %d", code)
	}
	rev := a.ops.Get().Rev(state.KindCatalog, "custom")
	// Two pages read rev: one edits A, the other adds B
	if code, _ := put(`{"types":[{"type":"shop/a","name":"A2"}],"base":[{"type":"shop/a","name":"A"}]}`, rev); code != http.StatusOK {
		t.Fatalf("edit A: %d", code)
	}
	code, _ := put(`{"types":[{"type":"shop/a","name":"A"},{"type":"shop/b","name":"B"}],"base":[{"type":"shop/a","name":"A"}]}`, rev)
	if code != http.StatusOK {
		t.Fatalf("add B from the old revision: %d", code)
	}
	got := a.ops.Get().Catalogs["custom"].Types
	if len(got) != 2 || got[0].Name != "A2" || got[1].Type != "shop/b" {
		t.Errorf("rows = %+v; want A edited and B added", got)
	}
	// A third page edits A too, from the old revision
	code, c := put(`{"types":[{"type":"shop/a","name":"A3"}],"base":[{"type":"shop/a","name":"A"}]}`, rev)
	if code != http.StatusConflict || c.Conflict.LastChange == nil {
		t.Errorf("the same row: %d %+v", code, c)
	}
	// An upload replaces everything, so it is refused from an old revision
	file := "apiVersion: healthmodels.azxmod.github.io/v1\nkind: ResourceTypes\nname: custom\ntypes:\n  - {type: shop/z, name: Z}\n"
	w := ctReq(a.catalogs.HandleUpload, http.MethodPost, fmt.Sprintf("/resource-types/custom/upload?rev=%d", rev), file, "admin", "Admin", vals)
	if w.Code != http.StatusConflict {
		t.Errorf("upload from an old revision: %d", w.Code)
	}
}

func TestAFollowSaveIsCheckedAgainstTheRowItRead(t *testing.T) {
	m := newModelApi(t)
	m.owned()
	put := func(body string) (int, reply.ConflictBody) {
		r := httptest.NewRequest(http.MethodPut, "/teams/2/follow", strings.NewReader(body))
		r.SetPathValue("id", "2")
		w := httptest.NewRecorder()
		m.a.teams.HandlePutFollow(w, as(r, "dana", "Viewer"))
		var c reply.ConflictBody
		_ = json.Unmarshal(w.Body.Bytes(), &c)
		return w.Code, c
	}
	if code, _ := put(`{"modelId":"custom/shop","subscription":{"kind":"following","all":true},"expect":null}`); code != http.StatusOK {
		t.Fatalf("follow: %d", code)
	}
	// A second page that also saw no row, following in another way
	code, c := put(`{"modelId":"custom/shop","subscription":{"kind":"following","all":true,"filter":"unhealthy"},"expect":null}`)
	if code != http.StatusConflict || c.Conflict.Current == nil {
		t.Errorf("a follow over one that appeared: %d %+v", code, c)
	}
	// Ending it as the page read it
	if code, _ := put(`{"modelId":"custom/shop","subscription":null,"expect":{"kind":"following","all":true}}`); code != http.StatusOK {
		t.Errorf("end: %d", code)
	}
}

var _ = ownership.KindAssigned
