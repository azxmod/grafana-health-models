package customeval

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/evaluator"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// fakeAnnotations is Grafana's query and annotation APIs, as far as the evaluator uses them.
type fakeAnnotations struct {
	mu    sync.Mutex
	posts []map[string]any
	query map[string]any // the last /api/ds/query body
	reply string
}

func (f *fakeAnnotations) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch r.Method + " " + r.URL.Path {
	case "POST /api/ds/query":
		_ = json.NewDecoder(r.Body).Decode(&f.query)
		_, _ = w.Write([]byte(f.reply))
	case "POST /api/annotations":
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		f.posts = append(f.posts, b)
		_, _ = w.Write([]byte(`{"id":1}`))
	case "GET /api/annotations":
		var out []map[string]any
		tags := r.URL.Query()["tags"]
		for _, p := range f.posts {
			have := map[string]bool{}
			for _, t := range p["tags"].([]any) {
				have[t.(string)] = true
			}
			ok := true
			for _, t := range tags {
				ok = ok && have[t]
			}
			if ok {
				out = append(out, map[string]any{"time": p["time"], "data": p["data"]})
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	default:
		http.NotFound(w, r)
	}
}

func TestQueryDatasourceReadsTheFirstNumericField(t *testing.T) {
	fake := &fakeAnnotations{reply: `{"results":{"A":{"status":200,"frames":[{"schema":{"fields":[{"type":"time"},{"type":"number"}]},
		"data":{"values":[[1,2,3],[1.5,null,2.5]]}}]}}}`}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := grafana.NewClient(srv.URL, "t", srv.Client())
	from := time.UnixMilli(1000)
	vals, err := queryDatasource(context.Background(), c, healthmodels.DatasourceRef{Type: "prometheus", UID: "prom"},
		json.RawMessage(`{"expr":"up"}`), from, from.Add(time.Minute))
	if err != nil || len(vals) != 2 || vals[0] != 1.5 || vals[1] != 2.5 {
		t.Fatalf("values = %v, %v", vals, err)
	}
	q := fake.query["queries"].([]any)[0].(map[string]any)
	ds := q["datasource"].(map[string]any)
	if q["expr"] != "up" || q["refId"] != "A" || ds["uid"] != "prom" || fake.query["from"] != "1000" || fake.query["to"] != "61000" {
		t.Errorf("request = %v", fake.query)
	}

	fake.reply = `{"results":{"A":{"status":400,"error":"bad expression"}}}`
	if _, err := queryDatasource(context.Background(), c, healthmodels.DatasourceRef{UID: "prom"}, nil, from, from); err == nil || err.Error() != "bad expression" {
		t.Errorf("err = %v", err)
	}
	fake.reply = `{"results":{"A":{"status":200,"frames":[]}}}`
	vals, err = queryDatasource(context.Background(), c, healthmodels.DatasourceRef{UID: "prom"}, nil, from, from)
	if err != nil || len(vals) != 0 {
		t.Errorf("no frames: %v, %v", vals, err)
	}
}

// testDB is an empty SQLite database for a test.
func testDB(t *testing.T) func() (*db.DB, error) {
	t.Helper()
	d := dbtest.DB(t)
	return func() (*db.DB, error) { return d, nil }
}

func TestDBStoreKeepsChanges(t *testing.T) {
	open := testDB(t)
	store := dbStore{open}
	ctx := context.Background()
	at := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	v := 7.5
	for _, c := range []evaluator.Change{
		{Time: at, Model: "shop", Entity: "web", Previous: "Healthy", State: "Unhealthy", Reason: "Latency"},
		{Time: at, Model: "shop", Entity: "web", Signal: "latency", Previous: "Healthy", State: "Unhealthy", Value: &v},
		{Time: at.Add(time.Minute), Model: "shop", Entity: "web", Previous: "Unhealthy", State: "Healthy"},
		{Time: at, Model: "other", Entity: "web", Previous: "Healthy", State: "Degraded"},
		{Time: at, Model: "shop", Entity: "web", Previous: "Healthy", State: "Unhealthy", Reason: "Latency"}, // the same again
	} {
		if err := store.Write(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	entity, err := store.Changes(ctx, "shop", "web", "", at.Add(-time.Hour), at.Add(time.Hour))
	if err != nil || len(entity) != 2 || entity[0].State != "Unhealthy" || entity[0].Reason != "Latency" || entity[0].Previous != "Healthy" ||
		entity[1].State != "Healthy" || !entity[1].Time.Equal(at.Add(time.Minute)) {
		t.Fatalf("entity changes = %v, %v", entity, err)
	}
	signal, err := store.Changes(ctx, "shop", "web", "latency", at.Add(-time.Hour), at.Add(time.Hour))
	if err != nil || len(signal) != 1 || signal[0].Value == nil || *signal[0].Value != 7.5 {
		t.Errorf("signal changes = %v, %v", signal, err)
	}
	if c, ok, err := store.Last(ctx, "shop", "web", "", at.Add(time.Hour)); !ok || err != nil || c.State != "Healthy" {
		t.Errorf("Last = %+v, %v, %v", c, ok, err)
	}
	if _, ok, err := store.Last(ctx, "shop", "web", "", at.Add(-time.Hour)); ok || err != nil {
		t.Errorf("Last before the first: %v, %v", ok, err)
	}
	// The tables key the model by its ID, as every other table does
	d, _ := open()
	if ts, _ := d.Transitions(ctx, "custom/shop", "web", at.Add(-time.Hour), at.Add(time.Hour)); len(ts) != 2 || ts[0].Model != "custom/shop" {
		t.Errorf("history under the ID = %v", ts)
	}
	if ts, _ := d.Transitions(ctx, "shop", "web", at.Add(-time.Hour), at.Add(time.Hour)); len(ts) != 0 {
		t.Errorf("history under the name = %v", ts)
	}
	// What was evaluated and when
	if _, ok, _ := store.Evaluated(ctx, "shop"); ok {
		t.Error("evaluated before any mark")
	}
	if err := store.Seen(ctx, "shop", at, []evaluator.EntityInfo{{Name: "web", DisplayName: "Web", Parent: "shop"}}); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := store.Evaluated(ctx, "shop"); !ok || err != nil || !got.Equal(at) {
		t.Errorf("Evaluated = %v, %v, %v", got, ok, err)
	}
	if es, _ := d.Entities(ctx, "custom/shop"); len(es) != 1 {
		t.Errorf("entities under the ID = %v", es)
	}
}

// TestCustomResources runs an evaluator over a model file against the fake Grafana and reads it through the
// resources the datasource uses.
func TestCustomResources(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(custom.DirEnv, dir)
	writeModel(t, dir)
	fake := &fakeAnnotations{reply: `{"results":{"A":{"status":200,"frames":[{"schema":{"fields":[{"type":"time"},{"type":"number"}]},
		"data":{"values":[[1],[9]]}}]}}}`}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := grafana.NewClient(srv.URL, "t", srv.Client())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ev := New(custom.New(dir), c, nil, testDB(t))
	if ev == nil {
		t.Fatal("no evaluator")
	}
	go ev.Run(ctx)
	mux := http.NewServeMux()
	Register(mux, ev)

	get := func(path string, out any) int {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code == http.StatusOK {
			if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
		return w.Code
	}
	var states map[string]custom.EntityStatus
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		get("/custom/states?model=shop", &states)
		if states["shop"].State == "Unhealthy" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("states = %+v", states)
		}
	}
	if s := states["web"].Signals["latency"]; s.Value == nil || *s.Value != 9 {
		t.Errorf("web = %+v", states["web"])
	}
	// Org Admins only
	for _, role := range []string{"Editor", "Viewer", ""} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/custom/status", nil)
		if role != "" {
			req = req.WithContext(backend.WithUser(req.Context(), &backend.User{Role: role}))
		}
		mux.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Errorf("status as %q = %d; want 403", role, w.Code)
		}
	}
	var st evaluator.Status
	var code int
	// The round's end (LastEvaluation) is set after its states are served
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		sw := httptest.NewRecorder()
		sreq := httptest.NewRequest(http.MethodGet, "/custom/status", nil)
		mux.ServeHTTP(sw, sreq.WithContext(backend.WithUser(sreq.Context(), &backend.User{Role: "Admin"})))
		code = sw.Code
		st = evaluator.Status{}
		_ = json.Unmarshal(sw.Body.Bytes(), &st)
		if st.LastEvaluation != nil || time.Now().After(deadline) {
			break
		}
	}
	if code != 200 || st.Dir != dir || st.LastEvaluation == nil || len(st.Models) != 1 ||
		st.Models[0].Name != "shop" || !st.Models[0].Ready || st.Models[0].Signals == 0 || len(st.Invalid) != 0 {
		t.Errorf("status = %d %+v", code, st)
	}
	now := time.Now()
	q := url.Values{"model": {"shop"}, "entity": {"web"}, "from": {now.Add(-time.Hour).Format(time.RFC3339)}, "to": {now.Add(time.Minute).Format(time.RFC3339)}}
	var h custom.EntityHistoryReply
	// The state is served as soon as it's evaluated; the change reaches the history when the store has written it
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		code := get("/custom/history?"+q.Encode(), &h)
		if code == 200 && h.End == "Unhealthy" && len(h.Transitions) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("entity history = %d %+v", code, h)
		}
	}
	q.Set("signal", "latency")
	var sh custom.SignalHistoryReply
	if code := get("/custom/history?"+q.Encode(), &sh); code != 200 || len(sh.Points) == 0 {
		t.Errorf("signal history = %d %+v", code, sh)
	}
	if code := get("/custom/history?model=shop", &h); code != http.StatusBadRequest {
		t.Errorf("incomplete request = %d", code)
	}
	mux2 := http.NewServeMux()
	Register(mux2, nil)
	w := httptest.NewRecorder()
	mux2.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/custom/states?model=shop", nil))
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "no Grafana access") {
		t.Errorf("without an evaluator: %d %s", w.Code, w.Body.String())
	}
}

func writeModel(t *testing.T, dir string) {
	t.Helper()
	yaml := "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: shop\nentities:\n  - name: shop\n  - name: web\n    signals:\n" +
		"      - name: latency\n        datasource: { uid: prom }\n        query: { expr: up }\n" +
		"        evaluationRules: { unhealthyRule: { operator: GreaterThan, threshold: 5 } }\nrelationships:\n  - { parent: shop, child: web }\n"
	if err := os.WriteFile(filepath.Join(dir, "shop.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
}
