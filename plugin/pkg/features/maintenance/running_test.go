package maintenance

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	hmmaint "github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// running is a window that began a minute ago, on the entities, for Platform (7).
func running(t *testing.T, x fixture, entityNames ...string) records.Window {
	t.Helper()
	return addWindow(t, x, hmmaint.Window{ID: "run", Name: "running", Targets: entities(entityNames...),
		Start: in(-time.Minute), End: in(time.Hour), Reason: "first"})
}

// putRunning edits the running window as the owner of the shop: the entities, and a length from now.
func putRunning(t *testing.T, x fixture, rev int64, length string, entityNames ...string) (int, windowView) {
	t.Helper()
	names, _ := json.Marshal(entityNames)
	body := fmt.Sprintf(`{"name":"second","targets":[{"modelId":%q,"entities":%s}],"duration":%q,"reason":"second","rev":%d}`, shopID, names, length, rev)
	w := request(x, "Viewer", http.MethodPut, "/maintenance/run", body)
	var v windowView
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	return w.Code, v
}

// A running window can be extended and shortened; its start stays, and the end must still be ahead.
func TestRunningWindowEndCanMoveButNotIntoThePast(t *testing.T) {
	x := newFixture(t)
	win := running(t, x, "checkout")
	code, v := putRunning(t, x, win.Rev, "3h", "checkout")
	if code != 200 || !v.Start.Equal(win.Start) || v.End.Sub(time.Now()) < 2*time.Hour+50*time.Minute || v.Reason != "second" || v.Status != "active" {
		t.Fatalf("extend: %d %+v", code, v)
	}
	if code, v = putRunning(t, x, v.Rev, "10m", "checkout"); code != 200 || time.Until(v.End) > 11*time.Minute || !v.Start.Equal(win.Start) {
		t.Fatalf("shorten: %d %+v", code, v)
	}
	past := fmt.Sprintf(`{"name":"x","targets":[{"modelId":%q}],"end":%q,"reason":"x","rev":%d}`, shopID, in(-time.Minute).UTC().Format(time.RFC3339), v.Rev)
	if w := request(x, "Viewer", http.MethodPut, "/maintenance/run", past); w.Code != http.StatusBadRequest {
		t.Errorf("an end in the past: %d %s", w.Code, w.Body)
	}
	if got, _ := x.n.Records().Window("run"); got.Phase != records.PhaseActive && got.Phase != records.PhaseNone || len(got.Pending) != 0 {
		t.Errorf("phase %q, pending %v", got.Phase, got.Pending)
	}
	// A stranger can't, nor can a stale save
	if w := requestAs(x, "stranger", "Viewer", http.MethodPut, "/maintenance/run", editBody("x", v.Rev)); w.Code != http.StatusForbidden {
		t.Errorf("a stranger: %d", w.Code)
	}
	if code, _ := putRunning(t, x, 0, "1h", "checkout"); code != http.StatusConflict {
		t.Errorf("stale: %d", code)
	}
}

// A target taken out of a running window releases what it held back; a target put in holds from then on.
func TestRunningWindowEditReleasesRemovedTargetsAndHoldsNewOnes(t *testing.T) {
	x := newFixture(t)
	win := running(t, x, "checkout")
	x.send(t, on("payments", "firing", "Unhealthy")) // below checkout: held
	if len(x.f.Calls) != 0 || len(x.n.Records().HeldGroups()) != 1 {
		t.Fatalf("not held: %v", x.f.Calls)
	}
	// The window moves to search: payments is no longer covered, so its alert posts
	if code, v := putRunning(t, x, win.Rev, "1h", "search"); code != 200 {
		t.Fatalf("edit: %d %+v", code, v)
	}
	if notifytest.Count(x.f.Calls, notifytest.PostCard) != 1 || len(x.n.Records().HeldGroups()) != 0 {
		t.Errorf("after removing the target: %v, held %v", x.f.Calls, x.n.Records().HeldGroups())
	}
	// Search is held now, and so is a target added later
	x.f.Calls = nil
	x.send(t, on("search", "firing", "Degraded"))
	if len(x.f.Calls) != 0 {
		t.Errorf("search isn't held: %v", x.f.Calls)
	}
	cur, _ := x.n.Records().Window("run")
	if code, _ := putRunning(t, x, cur.Rev, "1h", "search", "web"); code != 200 {
		t.Fatal("second edit")
	}
	x.send(t, on("web", "firing", "Unhealthy"))
	if notifytest.Count(x.f.Calls, notifytest.PostCard) != 0 {
		t.Errorf("the added target isn't held: %v", x.f.Calls)
	}
}

// A stop between the save of an edit and its work: the next round does it, from the record (Pending).
func TestRunningWindowEditSurvivesAStop(t *testing.T) {
	x := newFixture(t)
	win := running(t, x, "checkout")
	x.send(t, on("payments", "firing", "Unhealthy"))
	next := win
	next.Targets = entities("search")
	saved, err := x.n.Records().EditWindow(next, &win.Rev, "editor")
	if err != nil || len(saved.Pending) == 0 || !saved.Start.Equal(win.Start) {
		t.Fatalf("EditWindow: %v %+v", err, saved)
	}
	if len(x.f.Calls) != 0 {
		t.Fatalf("posted before the round: %v", x.f.Calls)
	}
	x.w.Round(context.Background()) // what the watcher does on the next start
	if notifytest.Count(x.f.Calls, notifytest.PostCard) != 1 {
		t.Errorf("the round did not release it: %v", x.f.Calls)
	}
	if got, _ := x.n.Records().Window("run"); len(got.Pending) != 0 {
		t.Errorf("pending stays: %v", got.Pending)
	}
}

// A running window keeps its start, so its end is measured from that start: a length from now that is within 90 days
// but ends more than 90 days after the start is refused.
func TestRunningWindowCannotBeExtendedPastTheLongestWindow(t *testing.T) {
	x := newFixture(t)
	win := running(t, x, "checkout")
	if code, v := putRunning(t, x, win.Rev, "2160h", "checkout"); code != http.StatusBadRequest {
		t.Fatalf("90 days from now: %d %+v", code, v)
	}
	if got, _ := x.n.Records().Window("run"); got.Rev != win.Rev || !got.End.Equal(win.End) {
		t.Errorf("a refused edit changed the window: %+v", got)
	}
	if code, _ := putRunning(t, x, win.Rev, "2100h", "checkout"); code != 200 {
		t.Errorf("within 90 days of the start: %d", code)
	}
}
