package maintenance

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	hmmaint "github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// annotations is a fake Grafana annotations API.
type annotations struct {
	mu    sync.Mutex
	calls []string
	posts []map[string]any
}

func (a *annotations) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.calls = append(a.calls, r.Method+" "+r.URL.Path)
		if r.Method == http.MethodPost {
			var b map[string]any
			_ = json.NewDecoder(r.Body).Decode(&b)
			a.posts = append(a.posts, b)
			_, _ = w.Write([]byte(`{"id": 42}`))
			return
		}
		_, _ = w.Write([]byte(`{"message":"ok"}`))
	})
}

// requestAs calls the maintenance resource as the user (a login and an org role), on the routes pkg/app serves it on.
func requestAs(x fixture, login, role, method, path, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /maintenance", x.w.HandleMaintenance)
	mux.HandleFunc("POST /maintenance", x.w.HandleMaintenance)
	mux.HandleFunc("POST /maintenance/{id}/end", x.w.HandleMaintenanceWindow)
	mux.HandleFunc("DELETE /maintenance/{id}", x.w.HandleMaintenanceWindow)
	mux.HandleFunc("PUT /maintenance/{id}", x.w.HandleMaintenanceWindow)
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r = r.WithContext(backend.WithUser(r.Context(), &backend.User{Login: login, Role: role}))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

// request is requestAs the user owner, whom a team that owns the shop makes a maintainer of it (role as given).
func request(x fixture, role, method, path, body string) *httptest.ResponseRecorder {
	return requestAs(x, "owner", role, method, path, body)
}

func TestMaintenanceResourceSchedulesEndsAndDeletes(t *testing.T) {
	ann := &annotations{}
	srv := httptest.NewServer(ann.handler())
	defer srv.Close()
	x := setup(t, options{grafana: grafana.NewClient(srv.URL, "sa", srv.Client())})

	body := `{"name":"Checkout work","targets":[{"modelId":"` + shopID + `","entities":["checkout"]}],"duration":"10m","reason":"DB upgrade"}`
	w := request(x, "Viewer", http.MethodPost, "/maintenance", body)
	if w.Code != 200 {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	var v windowView
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	if v.Status != "active" || v.Name != "Checkout work" || v.By != "owner" || v.End.Sub(v.Start) != 10*time.Minute ||
		len(v.Targets) != 1 || v.Targets[0].Model != "shop" || v.Targets[0].IsModel() || v.Targets[0].Entities[0].Title != "Checkout" {
		t.Errorf("window: %+v", v)
	}
	// The annotation region: time to timeEnd, tagged with the model, the entity and the kind, its text with the name
	if len(ann.posts) != 1 {
		t.Fatalf("annotations: %v", ann.calls)
	}
	p := ann.posts[0]
	tags, _ := json.Marshal(p["tags"])
	if p["timeEnd"].(float64) <= p["time"].(float64) || p["text"] != "Maintenance Checkout work: DB upgrade" ||
		string(tags) != `["azx-entity:checkout","azx-model:shop","azx-window:`+v.ID+`","kind=maintenance"]` {
		t.Errorf("annotation: %v", p)
	}
	// A notification in scope is held back
	x.send(t, on("payments", "firing", "Unhealthy"))
	if len(x.f.Calls) != 0 {
		t.Fatalf("calls: %v", x.f.Calls)
	}
	// Someone who owns no model of the window can't end it; an owner can
	if w := requestAs(x, "stranger", "Viewer", http.MethodPost, "/maintenance/"+v.ID+"/end", ""); w.Code != http.StatusForbidden {
		t.Errorf("a stranger ended it: %d", w.Code)
	}
	w = request(x, "Viewer", http.MethodPost, "/maintenance/"+v.ID+"/end", "")
	if w.Code != 200 {
		t.Fatalf("end: %d %s", w.Code, w.Body)
	}
	if !slices.Contains(ann.calls, "PATCH /api/annotations/42") {
		t.Errorf("annotation calls: %v", ann.calls)
	}
	if len(x.f.Calls) != 1 || x.f.Calls[0] != notifytest.PostCard {
		t.Errorf("after ending: %v", x.f.Calls)
	}
	if w := requestAs(x, "editor", "Editor", http.MethodPost, "/maintenance/"+v.ID+"/end", ""); w.Code != http.StatusConflict {
		t.Errorf("ending an ended window: %d", w.Code)
	}
	// Everyone reads; only Editors, Admins and owners remove
	if w := requestAs(x, "stranger", "Viewer", http.MethodGet, "/maintenance", ""); w.Code != http.StatusOK {
		t.Errorf("a Viewer listed: %d", w.Code)
	}
	if w := requestAs(x, "stranger", "Viewer", http.MethodDelete, "/maintenance/"+v.ID, ""); w.Code != http.StatusForbidden {
		t.Errorf("a stranger deleted: %d", w.Code)
	}
	w = requestAs(x, "editor", "Editor", http.MethodGet, "/maintenance?model_id="+shopID, "")
	if !strings.Contains(w.Body.String(), `"status":"past"`) {
		t.Errorf("list: %s", w.Body)
	}
	if w := requestAs(x, "lead", "Admin", http.MethodDelete, "/maintenance/"+v.ID, ""); w.Code != 200 {
		t.Errorf("an Admin's delete: %d %s", w.Code, w.Body)
	}
	if !slices.Contains(ann.calls, "DELETE /api/annotations/42") || len(x.n.Records().AllWindows()) != 0 {
		t.Errorf("after delete: %v, %d windows", ann.calls, len(x.n.Records().AllWindows()))
	}
}

func TestMaintenanceDeleteOfAnActiveWindowReleases(t *testing.T) {
	x := newFixture(t)
	addWindow(t, x, hmmaint.Window{Name: "w", End: in(time.Hour)})
	x.send(t, on("checkout", "firing", "Unhealthy"))
	if w := requestAs(x, "lead", "Admin", http.MethodDelete, "/maintenance/w1", ""); w.Code != 200 {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if len(x.f.Calls) != 1 || x.f.Calls[0] != notifytest.PostCard {
		t.Errorf("calls: %v", x.f.Calls)
	}
}

// A window names several models, the Model or chosen entities: each target holds back its own alerts and no other model's.
func TestMaintenanceResourceSchedulesSeveralTargets(t *testing.T) {
	x := newFixture(t)
	body := `{"name":"Shared database","targets":[{"modelId":"` + shopID + `","entities":["checkout","search"]},{"modelId":"other/model"}],"duration":"1h","reason":"shared database"}`
	x.w.models = func(context.Context) (map[string]string, error) {
		return map[string]string{shopID: "shop", "other/model": "other"}, nil
	}
	w := requestAs(x, "editor", "Editor", http.MethodPost, "/maintenance", body)
	if w.Code != 200 {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	var v windowView
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	if len(v.Targets) != 2 || !v.Targets[1].IsModel() || len(v.Targets[0].Entities) != 2 {
		t.Fatalf("targets: %+v", v.Targets)
	}
	if got := v.Summary(); got != "shop, other: Checkout, Search" {
		t.Errorf("summary: %q", got)
	}
	win, _ := x.n.Records().Window(v.ID)
	for _, c := range []struct {
		model, entity string
		want          bool
	}{{shopID, "payments", true}, {shopID, "web", false}, {"other/model", "anything", true}, {"third/model", "checkout", false}} {
		if got := win.Covers(c.model, c.entity, func() ([]hmmaint.Edge, error) {
			return []hmmaint.Edge{{Parent: "web", Child: "checkout"}, {Parent: "checkout", Child: "payments"}}, nil
		}); got != c.want {
			t.Errorf("covers %s/%s: %v, want %v", c.model, c.entity, got, c.want)
		}
	}
	// The list narrowed to a model has the window once, whatever its other targets
	if w := requestAs(x, "stranger", "Viewer", http.MethodGet, "/maintenance?model_id=other/model", ""); strings.Count(w.Body.String(), `"id":"`+v.ID+`"`) != 1 {
		t.Errorf("list by the second model: %s", w.Body)
	}
	if w := requestAs(x, "stranger", "Viewer", http.MethodGet, "/maintenance?model_id=third/model", ""); strings.Contains(w.Body.String(), v.ID) {
		t.Errorf("list by a model not in it: %s", w.Body)
	}
}

func TestMaintenanceResourceValidates(t *testing.T) {
	x := newFixture(t)
	later, sooner := in(2*time.Hour).UTC().Format(time.RFC3339), in(time.Hour).UTC().Format(time.RFC3339)
	shop := `{"modelId":"` + shopID + `"}`
	// Each case is refused for its own reason: the body is otherwise complete
	cases := map[string]struct{ body, message string }{
		"no name":        {`{"targets":[` + shop + `],"duration":"1h","reason":"upgrade"}`, "Give the window a name"},
		"blank name":     {`{"name":"  ","targets":[` + shop + `],"duration":"1h","reason":"upgrade"}`, "Give the window a name"},
		"long name":      {`{"name":"` + strings.Repeat("n", 61) + `","targets":[` + shop + `],"duration":"1h","reason":"upgrade"}`, "limited to 60"},
		"no targets":     {`{"name":"n","targets":[],"duration":"1h","reason":"upgrade"}`, "Add at least one model"},
		"no model":       {`{"name":"n","targets":[{}],"duration":"1h","reason":"upgrade"}`, "Choose the model in every target"},
		"no end":         {`{"name":"n","targets":[` + shop + `],"reason":"upgrade"}`, "end or a duration"},
		"end first":      {`{"name":"n","targets":[` + shop + `],"start":"` + later + `","end":"` + sooner + `","reason":"upgrade"}`, "end must be after the start"},
		"too long":       {`{"name":"n","targets":[` + shop + `],"duration":"4000h","reason":"upgrade"}`, "at most 90 days"},
		"unknown model":  {`{"name":"n","targets":[{"modelId":"nope"}],"duration":"1h","reason":"upgrade"}`, "No such model"},
		"unknown entity": {`{"name":"n","targets":[{"modelId":"` + shopID + `","entities":["nope"]}],"duration":"1h","reason":"upgrade"}`, "No entity"},
		"model twice":    {`{"name":"n","targets":[` + shop + `,{"modelId":"` + shopID + `","entities":["web"]}],"duration":"1h","reason":"upgrade"}`, "in the window twice"},
		"bad duration":   {`{"name":"n","targets":[` + shop + `],"duration":"soon","reason":"upgrade"}`, "duration is not a length"},
		"no reason":      {`{"name":"n","targets":[` + shop + `],"duration":"1h"}`, "Give the reason"},
		"blank reason":   {`{"name":"n","targets":[` + shop + `],"duration":"1h","reason":"   "}`, "Give the reason"},
	}
	for name, c := range cases {
		w := requestAs(x, "editor", "Editor", http.MethodPost, "/maintenance", c.body)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), c.message) {
			t.Errorf("%s: %d %s, want 400 with %q", name, w.Code, w.Body, c.message)
		}
	}
}

// Editors and Admins schedule anywhere; a Viewer needs the right for every model and entity the window covers.
func TestMaintenanceResourceChecksTheRightForEveryTarget(t *testing.T) {
	x := newFixture(t)
	x.w.models = func(context.Context) (map[string]string, error) {
		return map[string]string{shopID: "shop", "other/model": "other"}, nil
	}
	one := `{"name":"n","targets":[{"modelId":"` + shopID + `"}],"duration":"1h","reason":"upgrade"}`
	two := `{"name":"n","targets":[{"modelId":"` + shopID + `"},{"modelId":"other/model"}],"duration":"1h","reason":"upgrade"}`
	if w := request(x, "Viewer", http.MethodPost, "/maintenance", two); w.Code != http.StatusForbidden {
		t.Errorf("an owner of one model scheduled two: %d", w.Code)
	}
	if w := requestAs(x, "stranger", "Viewer", http.MethodPost, "/maintenance", one); w.Code != http.StatusForbidden {
		t.Errorf("a stranger scheduled: %d", w.Code)
	}
	if w := request(x, "Viewer", http.MethodPost, "/maintenance", one); w.Code != 200 {
		t.Errorf("the owner scheduled on their model: %d %s", w.Code, w.Body)
	}
	if w := requestAs(x, "editor", "Editor", http.MethodPost, "/maintenance", two); w.Code != 200 {
		t.Errorf("an Editor scheduled two: %d %s", w.Code, w.Body)
	}
	// The datasource's service account reads the list, and only that
	r := httptest.NewRequest(http.MethodGet, "/maintenance", nil)
	ctx := backend.WithUser(r.Context(), &backend.User{Login: "sa-1-extsvc-azxmod-healthmodels-datasource", Role: "None"})
	w := httptest.NewRecorder()
	x.w.HandleMaintenance(w, r.WithContext(ctx))
	if w.Code != 200 {
		t.Errorf("datasource account: %d", w.Code)
	}
}

func TestWindowLabelIsNameAndReason(t *testing.T) {
	w := hmmaint.Window{Name: "Upgrade", Reason: "Database upgrade"}
	if got := w.Label(); got != "Maintenance Upgrade: Database upgrade" {
		t.Errorf("label %q", got)
	}
}

func TestMaintenanceLeavesOutOfTheEnrichedAlerts(t *testing.T) {
	x := setup(t, options{enriched: true})
	x.send(t, on("checkout", "firing", "Unhealthy"))
	open := func() int {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/open-cards?team=7", nil)
		x.n.HandleOpenCards(w, r.WithContext(backend.WithUser(r.Context(), &backend.User{Login: "editor", Role: "Editor"})))
		var cards []notify.OpenCard
		_ = json.Unmarshal(w.Body.Bytes(), &cards)
		return len(cards)
	}
	if open() != 1 {
		t.Fatal("the open card isn't listed")
	}
	addWindow(t, x, hmmaint.Window{End: in(time.Hour)})
	if open() != 0 {
		t.Error("a card in maintenance is still listed")
	}
}
