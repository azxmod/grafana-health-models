package maintenance

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	hmmaint "github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

func scheduleUpcoming(t *testing.T, x fixture) windowView {
	t.Helper()
	start := in(time.Hour).UTC().Format(time.RFC3339)
	w := request(x, "Viewer", http.MethodPost, "/maintenance", `{"name":"first","targets":[{"modelId":"`+shopID+`","entities":["checkout"]}],"start":"`+start+`","duration":"30m","reason":"first"}`)
	if w.Code != 200 {
		t.Fatalf("schedule: %d %s", w.Code, w.Body)
	}
	var v windowView
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	if v.Status != "upcoming" || v.Rev != 1 || v.LastChange == nil || v.LastChange.By != "owner" {
		t.Fatalf("scheduled: %+v", v)
	}
	return v
}

// editBody is an edit of the window to the shop Model, later, with the revision read.
func editBody(reason string, rev int64) string {
	start := in(3 * time.Hour).UTC().Format(time.RFC3339)
	return fmt.Sprintf(`{"name":"edited","targets":[{"modelId":%q}],"start":%q,"duration":"1h","reason":%q,"rev":%d}`, shopID, start, reason, rev)
}

func TestMaintenanceEditChangesAnUpcomingWindow(t *testing.T) {
	x := newFixture(t)
	v := scheduleUpcoming(t, x)
	// Anyone with the right for the model edits it, not only who scheduled it
	w := requestAs(x, "editor", "Editor", http.MethodPut, "/maintenance/"+v.ID, editBody("second", v.Rev))
	if w.Code != 200 {
		t.Fatalf("edit: %d %s", w.Code, w.Body)
	}
	var e windowView
	_ = json.Unmarshal(w.Body.Bytes(), &e)
	if e.ID != v.ID || e.Rev != 2 || e.Name != "edited" || e.Reason != "second" || len(e.Targets[0].Entities) != 0 || e.By != "owner" ||
		e.End.Sub(e.Start) != time.Hour || e.LastChange.What != "edited it" || e.LastChange.By != "editor" {
		t.Errorf("edited: %+v", e)
	}
	if got, _ := x.n.Records().Window(v.ID); got.Rev != 2 || got.Reason != "second" {
		t.Errorf("stored: %+v", got)
	}
	if n := len(x.n.Records().AllWindows()); n != 1 {
		t.Errorf("%d windows; want the one edited", n)
	}
}

func TestMaintenanceEditRefusesAStaleRevisionWithTheCurrentWindow(t *testing.T) {
	x := newFixture(t)
	v := scheduleUpcoming(t, x)
	edit := func(reason string, rev int64) *http.Response {
		return requestAs(x, "lead", "Admin", http.MethodPut, "/maintenance/"+v.ID, editBody(reason, rev)).Result()
	}
	if r := edit("mine", 1); r.StatusCode != 200 {
		t.Fatalf("first edit: %d", r.StatusCode)
	}
	r := edit("theirs", 1)
	if r.StatusCode != http.StatusConflict {
		t.Fatalf("stale edit: %d", r.StatusCode)
	}
	var b struct {
		Message  string
		Conflict struct {
			Rev        int64
			LastChange windowChange
			Current    windowView
		}
	}
	_ = json.NewDecoder(r.Body).Decode(&b)
	if b.Conflict.Rev != 2 || b.Conflict.LastChange.By != "lead" || b.Conflict.Current.Reason != "mine" {
		t.Errorf("conflict: %+v", b)
	}
	if got, _ := x.n.Records().Window(v.ID); got.Reason != "mine" {
		t.Errorf("a stale edit overwrote: %+v", got)
	}
}

func TestMaintenanceEditNeedsTheRevisionAndAName(t *testing.T) {
	x := newFixture(t)
	v := scheduleUpcoming(t, x)
	body := fmt.Sprintf(`{"name":"n","targets":[{"modelId":%q}],"duration":"1h","reason":"upgrade"}`, shopID)
	if w := requestAs(x, "editor", "Editor", http.MethodPut, "/maintenance/"+v.ID, body); w.Code != http.StatusBadRequest {
		t.Errorf("without rev: %d %s", w.Code, w.Body)
	}
	body = fmt.Sprintf(`{"targets":[{"modelId":%q}],"duration":"1h","reason":"upgrade","rev":1}`, shopID)
	if w := requestAs(x, "editor", "Editor", http.MethodPut, "/maintenance/"+v.ID, body); w.Code != http.StatusBadRequest {
		t.Errorf("without a name: %d %s", w.Code, w.Body)
	}
}

// A Viewer who owns one model of a window with two may take their model out of it, not the other's, and not change
// anything else of the window.
func TestMaintenanceEditChecksTheRightForTheTargetsItChanges(t *testing.T) {
	x := newFixture(t)
	x.w.models = func(context.Context) (map[string]string, error) {
		return map[string]string{shopID: "shop", "other/model": "other"}, nil
	}
	start := in(time.Hour).UTC().Format(time.RFC3339)
	end := in(2 * time.Hour).UTC().Format(time.RFC3339)
	shop := `{"modelId":"` + shopID + `"}`
	other := `{"modelId":"other/model"}`
	w := requestAs(x, "editor", "Editor", http.MethodPost, "/maintenance", `{"name":"shared","targets":[`+shop+`,`+other+`],"start":"`+start+`","end":"`+end+`","reason":"shared"}`)
	if w.Code != 200 {
		t.Fatalf("schedule: %d %s", w.Code, w.Body)
	}
	var v windowView
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	put := func(login, targets, reason string, rev int64) int {
		body := fmt.Sprintf(`{"name":"shared","targets":[%s],"start":%q,"end":%q,"reason":%q,"rev":%d}`, targets, start, end, reason, rev)
		return requestAs(x, login, "Viewer", http.MethodPut, "/maintenance/"+v.ID, body).Code
	}
	if c := put("owner", other, "shared", v.Rev); c != 200 {
		t.Errorf("the owner of the shop took it out: %d", c)
	}
	v.Rev++
	if c := put("owner", shop, "shared", v.Rev); c != http.StatusForbidden {
		t.Errorf("the owner of the shop took the other model out: %d", c)
	}
	if c := put("owner", other, "another reason", v.Rev); c != http.StatusForbidden {
		t.Errorf("the owner of the shop changed the reason of the other model's window: %d", c)
	}
	if c := put("stranger", other, "shared", v.Rev); c != http.StatusForbidden {
		t.Errorf("a stranger: %d", c)
	}
}

func TestMaintenanceEditRefusesPastWindows(t *testing.T) {
	x := newFixture(t)
	active := addWindow(t, x, hmmaint.Window{ID: "active", Name: "a", Start: in(-time.Minute), End: in(time.Hour)})
	past := addWindow(t, x, hmmaint.Window{ID: "past", Name: "p", Start: in(-2 * time.Hour), End: in(-time.Hour)})
	if w := requestAs(x, "editor", "Editor", http.MethodPut, "/maintenance/"+past.ID, editBody("upgrade", 0)); w.Code != http.StatusConflict {
		t.Errorf("edit of a past window: %d %s", w.Code, w.Body)
	}
	if w := requestAs(x, "editor", "Editor", http.MethodPut, "/maintenance/nope", `{"rev":0}`); w.Code != http.StatusNotFound {
		t.Errorf("unknown: %d", w.Code)
	}
	if w := requestAs(x, "stranger", "Viewer", http.MethodPut, "/maintenance/"+active.ID, editBody("x", 0)); w.Code != http.StatusForbidden {
		t.Errorf("a stranger: %d", w.Code)
	}
}

// A gone model's targets leave a window: the annotation that lost a target is patched, the one of a window that went
// is deleted.
func TestForgottenModelsUpdateTheAnnotations(t *testing.T) {
	ann := &annotations{}
	srv := httptest.NewServer(ann.handler())
	defer srv.Close()
	x := setup(t, options{grafana: grafana.NewClient(srv.URL, "sa", srv.Client())})
	w := records.Window{Window: hmmaint.Window{ID: "w1", Targets: entities("checkout")}, Annotation: 7}
	gone := records.Window{Window: hmmaint.Window{ID: "w2"}, Annotation: 8}
	x.w.Forgotten(context.Background(), []records.Window{w}, []records.Window{gone})
	if !slices.Contains(ann.calls, "PATCH /api/annotations/7") || !slices.Contains(ann.calls, "DELETE /api/annotations/8") {
		t.Errorf("annotation calls: %v", ann.calls)
	}
}
