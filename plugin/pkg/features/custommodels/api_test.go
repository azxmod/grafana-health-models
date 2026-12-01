package custommodels

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
	"github.com/azxmod/grafana-health-models/pkg/platform/routes"
)

const shop = `{"apiVersion":"healthmodels.azxmod.github.io/v1","kind":"HealthModel","name":"shop",
 "entities":[{"name":"shop"},{"name":"web","signals":[{"name":"latency","datasource":{"uid":"testdata"},"query":{"scenarioId":"random_walk"},
 "evaluationRules":{"unhealthyRule":{"operator":"GreaterThan","threshold":1}}}]}],"relationships":[{"parent":"shop","child":"web"}]}`

// named is the model shop under another name.
func named(n string) string {
	return strings.NewReplacer(`"name":"shop"`, `"name":"`+n+`"`, `"parent":"shop"`, `"parent":"`+n+`"`).Replace(shop)
}

type fixture struct {
	t      *testing.T
	api    *API
	ops    *operations.Store
	mux    *http.ServeMux
	folder map[string]string
	now    time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	x := &fixture{t: t, folder: map[string]string{}, now: time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)}
	x.ops = operations.New(state.OpenUnlocked(state.Use(dbtest.DB(t))), nil)
	x.api = &API{Ops: x.ops, Folder: func(context.Context) map[string]string { return x.folder },
		SaveFailed: func(w http.ResponseWriter, err error) { reply.SaveFailed(w, err, func() string { return "" }) },
		Now:        func() time.Time { return x.now }}
	x.mux = http.NewServeMux()
	same := func(h http.HandlerFunc) http.HandlerFunc { return h }
	x.api.Routes(x.mux, routes.Wrap{Reads: same, Writes: same})
	return x
}

func (x *fixture) do(method, path, body, role string) (int, string, http.Header) {
	x.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r = r.WithContext(backend.WithUser(r.Context(), &backend.User{Login: "sa-1-terraform", Role: role}))
	w := httptest.NewRecorder()
	x.mux.ServeHTTP(w, r)
	return w.Code, strings.TrimSpace(w.Body.String()), w.Header()
}

func (x *fixture) must(method, path, body string, want int) (string, http.Header) {
	x.t.Helper()
	code, out, h := x.do(method, path, body, "Admin")
	if code != want {
		x.t.Fatalf("%s %s: %d %s, want %d", method, path, code, out, want)
	}
	return out, h
}

func TestPutGetDelete(t *testing.T) {
	x := newFixture(t)
	out, h := x.must("PUT", "/custom-models/shop", shop, 200)
	if h.Get("ETag") == "" || !strings.Contains(out, `"name":"shop"`) {
		t.Fatalf("PUT answered %s %v", out, h)
	}
	got, _ := x.must("GET", "/custom-models/shop", "", 200)
	if got != out {
		t.Errorf("GET differs from PUT:\n%s\n%s", got, out)
	}
	var back map[string]any
	if err := json.Unmarshal([]byte(got), &back); err != nil || back["kind"] != "HealthModel" {
		t.Errorf("GET = %s (%v)", got, err)
	}
	list, _ := x.must("GET", "/custom-models", "", 200)
	if !strings.Contains(list, `"name":"shop"`) || !strings.Contains(list, `"source":"api"`) || !strings.Contains(list, `sa-1-terraform`) {
		t.Errorf("list = %s", list)
	}
	x.must("DELETE", "/custom-models/shop", "", 204)
	x.must("GET", "/custom-models/shop", "", 404)
	x.must("DELETE", "/custom-models/shop", "", 404)
}

func TestTheNameInTheBodyIsTheNameInThePath(t *testing.T) {
	x := newFixture(t)
	x.must("PUT", "/custom-models/other", shop, 400)
	// Absent, it is the path's
	body := strings.Replace(shop, `"name":"shop",`, "", 1)
	out, _ := x.must("PUT", "/custom-models/shop", body, 200)
	if !strings.Contains(out, `"name":"shop"`) {
		t.Errorf("name not added: %s", out)
	}
	x.must("PUT", "/custom-models/bad%20name", shop, 400)
}

func TestInvalidModelsAnswerWithTheParsersErrors(t *testing.T) {
	x := newFixture(t)
	body := strings.Replace(shop, `"GreaterThan"`, `"Above"`, 1)
	out, _ := x.must("PUT", "/custom-models/shop", body, 400)
	var e struct {
		Message string   `json:"message"`
		Errors  []string `json:"errors"`
	}
	if err := json.Unmarshal([]byte(out), &e); err != nil || len(e.Errors) != 1 ||
		!strings.Contains(e.Errors[0], "api/shop") || !strings.Contains(e.Errors[0], "isn't one of GreaterThan") || !strings.Contains(e.Errors[0], "evaluationRules.unhealthyRule.operator") {
		t.Errorf("answer = %s", out)
	}
	x.must("PUT", "/custom-models/shop", `{"unknown":1}`, 400)
	x.must("PUT", "/custom-models/shop", `[1]`, 400)
	x.must("PUT", "/custom-models/shop", `{"name":"shop"} {}`, 400)
	x.must("GET", "/custom-models/shop", "", 404) // nothing was stored
}

func TestOnlyAdminsUseTheAPI(t *testing.T) {
	x := newFixture(t)
	for _, role := range []string{"Editor", "Viewer"} {
		for _, c := range [][2]string{{"PUT", "/custom-models/shop"}, {"GET", "/custom-models/shop"}, {"GET", "/custom-models"}, {"DELETE", "/custom-models/shop"}} {
			if code, _, _ := x.do(c[0], c[1], shop, role); code != 403 {
				t.Errorf("%s %s as %s: %d", c[0], c[1], role, code)
			}
		}
	}
}

func TestAStaleSaveIs409WithTheCurrentModelAndWhoChangedIt(t *testing.T) {
	x := newFixture(t)
	_, h := x.must("PUT", "/custom-models/shop", shop, 200)
	rev := strings.Trim(h.Get("ETag"), `"`)
	changed := strings.Replace(shop, `"threshold":1`, `"threshold":5`, 1)
	x.must("PUT", "/custom-models/shop?rev="+rev, changed, 200) // the revision it read: saved
	out, _ := x.must("PUT", "/custom-models/shop?rev="+rev, strings.Replace(shop, `"threshold":1`, `"threshold":9`, 1), 409)
	var c reply.ConflictBody
	if err := json.Unmarshal([]byte(out), &c); err != nil || c.Conflict.LastChange == nil || c.Conflict.LastChange.By != "sa-1-terraform" ||
		c.Conflict.Rev == 0 || !strings.Contains(out, `"threshold":5`) || !strings.Contains(c.Message, "sa-1-terraform") {
		t.Errorf("conflict = %s (%v)", out, err)
	}
	x.must("DELETE", "/custom-models/shop?rev="+rev, "", 409)
	// The stale save of what is stored is no conflict
	x.must("PUT", "/custom-models/shop?rev="+rev, changed, 200)
	// Without a revision the last write wins
	x.must("PUT", "/custom-models/shop", shop, 200)
	// A new model is saved from revision 0 only
	x.must("PUT", "/custom-models/orders?rev=7", named("orders"), 409)
	x.must("DELETE", "/custom-models/shop?rev="+strings.Trim(mustETag(t, x), `"`), "", 204)
}

func mustETag(t *testing.T, x *fixture) string {
	t.Helper()
	_, h := x.must("GET", "/custom-models/shop", "", 200)
	return h.Get("ETag")
}

func TestTheSameModelAgainChangesNothing(t *testing.T) {
	x := newFixture(t)
	x.must("PUT", "/custom-models/shop", shop, 200)
	before := x.ops.Get()
	x.now = x.now.Add(time.Hour)
	// The same model in another key order and layout
	var v map[string]any
	_ = json.Unmarshal([]byte(shop), &v)
	again, _ := json.MarshalIndent(v, "", "    ")
	x.must("PUT", "/custom-models/shop", string(again), 200)
	after := x.ops.Get()
	if before.Rev(state.KindCustomModel, "shop") != after.Rev(state.KindCustomModel, "shop") || !after.CustomModels["shop"].LastChange.At.Equal(before.CustomModels["shop"].LastChange.At) {
		t.Errorf("rev %d → %d, last change %v → %v", before.Rev(state.KindCustomModel, "shop"), after.Rev(state.KindCustomModel, "shop"),
			before.CustomModels["shop"].LastChange, after.CustomModels["shop"].LastChange)
	}
}

func TestModelsOfTheFolderAreProvisioned(t *testing.T) {
	x := newFixture(t)
	x.folder["shop"] = "shop.yaml"
	for _, c := range [][2]string{{"PUT", shop}, {"DELETE", ""}} {
		out, _ := x.must(c[0], "/custom-models/shop", c[1], 423)
		if !strings.Contains(out, "shop.yaml") {
			t.Errorf("%s: %s", c[0], out)
		}
	}
	x.must("GET", "/custom-models/shop", "", 404)
	list, _ := x.must("GET", "/custom-models", "", 200)
	if !strings.Contains(list, `"source":"folder"`) || !strings.Contains(list, `"file":"shop.yaml"`) {
		t.Errorf("list = %s", list)
	}
	// Another name is free; when the file goes, the name is free again
	x.must("PUT", "/custom-models/orders", named("orders"), 200)
	delete(x.folder, "shop")
	x.must("PUT", "/custom-models/shop", shop, 200)
}

// A model made on one replica shows on the other, and the evaluator's source reads it from there.
func TestAReplicaSeesTheModelsOfTheHolder(t *testing.T) {
	t.Cleanup(state.SetReloadEvery(0))
	d := statetest.DB(t)
	holder := &API{Ops: operations.New(state.OpenUnlocked(state.Use(d)), nil),
		SaveFailed: func(w http.ResponseWriter, err error) { reply.SaveFailed(w, err, func() string { return "" }) }}
	replica := &API{Ops: operations.New(state.Open(state.Use(d)), nil)} // never holds
	mux := http.NewServeMux()
	same := func(h http.HandlerFunc) http.HandlerFunc { return h }
	holder.Routes(mux, routes.Wrap{Reads: same, Writes: same})
	r := httptest.NewRequest("PUT", "/custom-models/shop", strings.NewReader(shop))
	r = r.WithContext(backend.WithUser(r.Context(), &backend.User{Login: "admin", Role: "Admin"}))
	if w := httptest.NewRecorder(); func() int { mux.ServeHTTP(w, r); return w.Code }() != 200 {
		t.Fatal("PUT failed")
	}
	list, err := replica.StoredModels(context.Background())
	if err != nil || len(list) != 1 || list[0].Name != "shop" || list[0].Rev == 0 {
		t.Fatalf("the replica reads %v, %v", list, err)
	}
	src := custom.New("")
	src.SetStored(replica)
	if models, err := src.Models(context.Background()); err != nil || len(models) != 1 || models[0].ID != "custom/shop" {
		t.Errorf("the replica's source serves %v, %v", models, err)
	}
}

func TestDefinitionsAreForTheDatasource(t *testing.T) {
	x := newFixture(t)
	x.must("PUT", "/custom-models/shop", shop, 200)
	code, out, _ := x.do("GET", "/custom/definitions", "", "Viewer")
	var got struct {
		Models []custom.Stored `json:"models"`
	}
	if code != 200 || json.Unmarshal([]byte(out), &got) != nil || len(got.Models) != 1 || got.Models[0].Name != "shop" {
		t.Errorf("definitions = %d %s", code, out)
	}
	if _, errs := custom.ParseStored("shop", got.Models[0].Definition); len(errs) > 0 {
		t.Errorf("what the datasource reads doesn't parse: %v", errs)
	}
}

// nesting is a model whose second entity nests the model other.
func nesting(name, other string) string {
	return `{"apiVersion":"healthmodels.azxmod.github.io/v1","kind":"HealthModel","name":"` + name + `",
 "entities":[{"name":"` + name + `"},{"name":"inner","nests":{"model":"` + other + `"}}],"relationships":[{"parent":"` + name + `","child":"inner"}]}`
}

// A ring of nested models is refused at the PUT, naming the ring; nesting a model that exists, or one that doesn't yet, is fine.
func TestARingOfNestedModelsIsRefusedAtThePut(t *testing.T) {
	x := newFixture(t)
	x.api.Loaded = func(context.Context) []*format.Model {
		var out []*format.Model
		for name, m := range x.ops.Get().CustomModels {
			if parsed, errs := custom.ParseStored(name, m.Definition); len(errs) == 0 {
				out = append(out, parsed)
			}
		}
		return out
	}
	x.must("PUT", "/custom-models/a", nesting("a", "b"), 200) // b is not there yet
	out, _ := x.must("PUT", "/custom-models/b", nesting("b", "a"), 400)
	if !strings.Contains(out, "nest each other in a ring") || !strings.Contains(out, "b → a → b") {
		t.Errorf("answer = %s", out)
	}
	x.must("GET", "/custom-models/b", "", 404)
	x.must("PUT", "/custom-models/b", nesting("b", "c"), 200)
	x.must("PUT", "/custom-models/a", nesting("a", "a"), 400) // itself
}

// When the state can't be read the models are not answered, not answered as none: the datasource and the evaluator keep
// what they had.
func TestWithoutTheStateTheDefinitionsAre503(t *testing.T) {
	x := newFixture(t)
	x.must("PUT", "/custom-models/shop", shop, 200)
	x.api.Unavailable = func() string { return "the database is still opening" }
	code, out, h := x.do("GET", "/custom/definitions", "", "Viewer")
	if code != 503 || !strings.Contains(out, "still opening") || h.Get("Retry-After") == "" {
		t.Errorf("definitions = %d %s %v", code, out, h)
	}
	if list, err := x.api.StoredModels(context.Background()); err == nil || list != nil {
		t.Errorf("StoredModels = %v, %v", list, err)
	}
	x.api.Unavailable = func() string { return "" }
	if code, _, _ := x.do("GET", "/custom/definitions", "", "Viewer"); code != 200 {
		t.Errorf("definitions with the state = %d", code)
	}
}

// A file that takes the name of a stored model later doesn't strand it: GET answers the stored copy and DELETE removes it
// (so Terraform can destroy it); PUT stays 423.
func TestAStoredModelThatAFileTookCanStillBeDeleted(t *testing.T) {
	x := newFixture(t)
	x.must("PUT", "/custom-models/shop", shop, 200)
	x.folder["shop"] = "shop.yaml"
	x.must("PUT", "/custom-models/shop", shop, 423)
	got, _ := x.must("GET", "/custom-models/shop", "", 200)
	if !strings.Contains(got, `"name":"shop"`) {
		t.Errorf("GET = %s", got)
	}
	list, _ := x.must("GET", "/custom-models", "", 200)
	if !strings.Contains(list, `"source":"folder"`) || !strings.Contains(list, `"source":"api"`) {
		t.Errorf("list = %s", list)
	}
	x.must("DELETE", "/custom-models/shop", "", 204)
	x.must("GET", "/custom-models/shop", "", 404)
	x.must("DELETE", "/custom-models/shop", "", 423) // nothing stored: the file's
}

// putYAML sends a YAML body as an Admin.
func (x *fixture) putYAML(path, body string) (int, string) {
	x.t.Helper()
	r := httptest.NewRequest("PUT", path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/yaml")
	r = r.WithContext(backend.WithUser(r.Context(), &backend.User{Login: "anna", Role: "Admin"}))
	w := httptest.NewRecorder()
	x.mux.ServeHTTP(w, r)
	return w.Code, strings.TrimSpace(w.Body.String())
}

func TestYAMLInAndOut(t *testing.T) {
	x := newFixture(t)
	x.must("PUT", "/custom-models/shop", shop, 200)
	file, h := x.must("GET", "/custom-models/shop.yaml", "", 200)
	if !strings.HasPrefix(file, "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: shop\nentities:") || !strings.Contains(h.Get("Content-Disposition"), "shop.yaml") {
		t.Fatalf("download = %s %v", file, h)
	}
	// The download is a model again, and the same one: nothing is written
	rev := h.Get("ETag")
	if code, out := x.putYAML("/custom-models/shop", file); code != 200 {
		t.Fatalf("PUT yaml = %d %s", code, out)
	}
	if _, h2 := x.must("GET", "/custom-models/shop", "", 200); h2.Get("ETag") != rev {
		t.Errorf("the same model as YAML changed the revision: %s then %s", rev, h2.Get("ETag"))
	}
	// Another name from the same text is a new model
	if code, out := x.putYAML("/custom-models/copy", strings.ReplaceAll(file, "shop", "copy")); code != 200 {
		t.Errorf("PUT copy = %d %s", code, out)
	}
	x.must("GET", "/custom-models/nothing.yaml", "", 404)
}

func TestYAMLErrorsHaveLines(t *testing.T) {
	x := newFixture(t)
	x.must("PUT", "/custom-models/shop", shop, 200)
	file, _ := x.must("GET", "/custom-models/shop.yaml", "", 200)
	code, out := x.putYAML("/custom-models/other", strings.Replace(file, "GreaterThan", "Above", 1))
	if code != 400 || !strings.Contains(out, "other.yaml:") || !strings.Contains(out, "isn't one of GreaterThan") {
		t.Errorf("answer = %d %s", code, out)
	}
	if code, out := x.putYAML("/custom-models/other", file); code != 400 || !strings.Contains(out, "not the name in the path") {
		t.Errorf("name mismatch = %d %s", code, out)
	}
	if code, _ := x.putYAML("/custom-models/other", "a: [\n"); code != 400 {
		t.Errorf("broken yaml = %d", code)
	}
}

func TestAFolderModelDownloadsAsItsFile(t *testing.T) {
	x := newFixture(t)
	x.folder["demo"] = "demo.yaml"
	x.api.FolderFile = func(_ context.Context, name string) ([]byte, bool, error) {
		return []byte("name: " + name + "\n"), true, nil
	}
	if out, _ := x.must("GET", "/custom-models/demo.yaml", "", 200); out != "name: demo" {
		t.Errorf("download = %q", out)
	}
	if code, _ := x.putYAML("/custom-models/demo", "name: demo\n"); code != 423 {
		t.Errorf("PUT of a folder model = %d", code)
	}
}

func TestYAMLScalarsStayAsWritten(t *testing.T) {
	x := newFixture(t)
	x.must("PUT", "/custom-models/shop", shop, 200)
	text, _ := x.must("GET", "/custom-models/shop.yaml", "", 200)
	// An unquoted date, and a number that is a name, are text to the parser; stored they are the same text
	dated := strings.Replace(text, "  - name: web\n", "  - name: web\n    displayName: 2024-01-01\n", 1)
	if code, out := x.putYAML("/custom-models/shop", dated); code != 200 {
		t.Fatalf("PUT = %d %s", code, out)
	}
	got, _ := x.must("GET", "/custom-models/shop", "", 200)
	if !strings.Contains(got, `"displayName":"2024-01-01"`) {
		t.Errorf("the date was changed: %s", got)
	}
}

func TestACreateOnlySaveRefusesAStoredName(t *testing.T) {
	x := newFixture(t)
	put := func(body string) int {
		r := httptest.NewRequest("PUT", "/custom-models/shop", strings.NewReader(body))
		r.Header.Set("If-None-Match", "*")
		r = r.WithContext(backend.WithUser(r.Context(), &backend.User{Login: "anna", Role: "Admin"}))
		w := httptest.NewRecorder()
		x.mux.ServeHTTP(w, r)
		return w.Code
	}
	if code := put(shop); code != 200 {
		t.Fatalf("first = %d", code)
	}
	if code := put(shop); code != 200 {
		t.Errorf("the same model again = %d, want 200 (nothing changes)", code)
	}
	if code := put(strings.Replace(shop, `"latency"`, `"other"`, 1)); code != 412 {
		t.Errorf("another definition under a stored name = %d, want 412", code)
	}
}

func TestAFolderFileWinsTheDownload(t *testing.T) {
	x := newFixture(t)
	x.must("PUT", "/custom-models/demo", named("demo"), 200)
	x.folder["demo"] = "demo.yaml"
	x.api.FolderFile = func(_ context.Context, name string) ([]byte, bool, error) { return []byte("from: file\n"), true, nil }
	if out, _ := x.must("GET", "/custom-models/demo.yaml", "", 200); out != "from: file" {
		t.Errorf("download = %q, want the folder's file", out)
	}
}
