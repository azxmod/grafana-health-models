package maintenance

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	hmmaint "github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// everyDay is a daily rule in UTC that began ten minutes ago and lasts an hour: an occurrence is running now.
func everyDay() string {
	at := time.Now().Add(-10 * time.Minute).UTC().Format("15:04")
	// from two days ago: a run that began before midnight UTC is still the running occurrence
	from := time.Now().Add(-48 * time.Hour).UTC().Format(time.DateOnly)
	return fmt.Sprintf(`{"interval":1,"unit":"day","at":%q,"minutes":60,"location":"UTC","startsOn":%q}`, at, from)
}

func repeatingBody(name, rule string) string {
	return fmt.Sprintf(`{"name":%q,"reason":"patching","targets":[{"modelId":%q}],"repeat":%s}`, name, shopID, rule)
}

func schedule(t *testing.T, x fixture, body string) windowView {
	t.Helper()
	w := request(x, "Viewer", http.MethodPost, "/maintenance", body)
	if w.Code != 200 {
		t.Fatalf("schedule: %d %s", w.Code, w.Body)
	}
	var v windowView
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	return v
}

func TestRepeatingWindowHoldsItsRunningOccurrence(t *testing.T) {
	x := newFixture(t)
	v := schedule(t, x, repeatingBody("nightly", everyDay()))
	if v.Status != "active" || v.Repeat == nil || v.Repeat.Interval != 1 || v.Repeat.StartsOn == "" ||
		v.End.Sub(v.Start) != time.Hour || time.Since(v.Start) < 9*time.Minute {
		t.Fatalf("window: %+v", v)
	}
	// the occurrence holds like a window of its own
	if x.w.Hold(context.Background(), on("checkout", "firing", "Unhealthy"), time.Now()) == nil {
		t.Error("the running occurrence holds nothing")
	}
}

func TestEndingAnOccurrenceMovesTheSeriesOnAndKeepsTheOccurrenceAsPast(t *testing.T) {
	x := newFixture(t)
	v := schedule(t, x, repeatingBody("nightly", everyDay()))
	w := request(x, "Viewer", http.MethodPost, "/maintenance/"+v.ID+"/end", `{}`)
	if w.Code != 200 {
		t.Fatalf("end: %d %s", w.Code, w.Body)
	}
	all := x.n.Records().AllWindows()
	if len(all) != 2 {
		t.Fatalf("%d windows, want the series and the occurrence that ran: %+v", len(all), all)
	}
	series, ok := x.n.Records().Window(v.ID)
	if !ok || series.Status(time.Now()) != "upcoming" || !series.Start.After(v.Start) || series.Phase != records.PhaseNone || series.Repeat == nil {
		t.Fatalf("series: %+v", series)
	}
	var past records.Window
	for id, o := range all {
		if id != v.ID {
			past = o
		}
	}
	if past.Series != v.ID || past.Status(time.Now()) != "past" || !past.Start.Equal(v.Start) || past.End.After(time.Now()) ||
		past.ID != fmt.Sprintf("%s-%d", v.ID, v.Start.Unix()) || past.Repeat == nil {
		t.Fatalf("past occurrence: %+v", past)
	}
	// the occurrence that ran is not rolled again by later rounds; the series stays one
	x.w.Round(context.Background())
	if n := len(x.n.Records().AllWindows()); n != 2 {
		t.Errorf("%d windows after another round", n)
	}
	// deleting the series ends it; the past occurrence stays
	if w := request(x, "Viewer", http.MethodDelete, "/maintenance/"+v.ID, ""); w.Code != 200 {
		t.Fatalf("delete: %d", w.Code)
	}
	if _, ok := x.n.Records().Window(v.ID); ok {
		t.Error("the series is still there")
	}
}

func TestAnOccurrenceThePluginNeverSawBeginLeavesNoPastRecord(t *testing.T) {
	x := newFixture(t)
	rule := &hmmaint.Repeat{Interval: 1, Unit: "day", At: "03:00", Minutes: 60, Location: "UTC", StartsOn: "2026-01-01"}
	start := time.Now().Add(-72 * time.Hour).UTC().Truncate(time.Hour)
	// it began and ended while the plugin was stopped: no phase was ever written
	addWindow(t, x, hmmaint.Window{ID: "gap", Name: "gap", Targets: entities(), Start: start, End: start.Add(time.Hour), Repeat: rule})
	x.w.Round(context.Background())
	all := x.n.Records().AllWindows()
	if len(all) != 1 {
		t.Fatalf("%d windows: %+v", len(all), all)
	}
	if s := all["gap"]; s.Status(time.Now()) == "past" || !s.End.After(time.Now()) {
		t.Errorf("series: %+v", s)
	}
}

func TestRepeatingWindowRefusesAnOverlapAndABadRule(t *testing.T) {
	x := newFixture(t)
	for name, rule := range map[string]string{
		"overlap":  `{"interval":1,"unit":"day","at":"02:00","minutes":1500,"location":"UTC"}`,
		"no days":  `{"interval":1,"unit":"week","at":"02:00","minutes":60,"location":"UTC"}`,
		"no zone":  `{"interval":1,"unit":"day","at":"02:00","minutes":60,"location":"Mars/Olympus"}`,
		"interval": `{"interval":0,"unit":"day","at":"02:00","minutes":60,"location":"UTC"}`,
	} {
		w := request(x, "Viewer", http.MethodPost, "/maintenance", repeatingBody(name, rule))
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
		if name == "overlap" && !strings.Contains(w.Body.String(), "gap between occurrences") {
			t.Errorf("overlap says: %s", w.Body)
		}
	}
	if n := len(x.n.Records().AllWindows()); n != 0 {
		t.Errorf("%d windows saved", n)
	}
}

func TestEditingARunningSeriesChangesTheRuleFromTheNextOccurrence(t *testing.T) {
	x := newFixture(t)
	v := schedule(t, x, repeatingBody("nightly", everyDay()))
	// a longer occurrence in the rule: the running one keeps its start and end, the rule is the new one
	rule := strings.Replace(everyDay(), `"minutes":60`, `"minutes":120`, 1)
	body := fmt.Sprintf(`{"name":"nightly 2","reason":"patching","targets":[{"modelId":%q}],"repeat":%s,"rev":%d}`, shopID, rule, v.Rev)
	w := request(x, "Viewer", http.MethodPut, "/maintenance/"+v.ID, body)
	if w.Code != 200 {
		t.Fatalf("edit: %d %s", w.Code, w.Body)
	}
	got, _ := x.n.Records().Window(v.ID)
	if !got.Start.Equal(v.Start) || !got.End.Equal(v.End) || got.Repeat.Minutes != 120 || got.Name != "nightly 2" {
		t.Errorf("stored: %+v", got)
	}
	// a running window can't change between once and repeating
	once := fmt.Sprintf(`{"name":"x","reason":"x","targets":[{"modelId":%q}],"duration":"1h","rev":%d}`, shopID, got.Rev)
	if w := request(x, "Viewer", http.MethodPut, "/maintenance/"+v.ID, once); w.Code != http.StatusBadRequest {
		t.Errorf("once from repeating: %d %s", w.Code, w.Body)
	}
}

func TestAOnceWindowKeepsItsTimeZone(t *testing.T) {
	x := newFixture(t)
	body := func(zone string) string {
		return fmt.Sprintf(`{"name":"once","reason":"r","duration":"1h","zone":%q,"targets":[{"modelId":%q}]}`, zone, shopID)
	}
	v := schedule(t, x, body("Asia/Tokyo"))
	if v.Zone != "Asia/Tokyo" {
		t.Errorf("zone %q", v.Zone)
	}
	if got, _ := x.n.Records().Window(v.ID); got.Zone != "Asia/Tokyo" {
		t.Errorf("stored zone %q", got.Zone)
	}
	if w := request(x, "Viewer", http.MethodPost, "/maintenance", body("Mars/Olympus")); w.Code != http.StatusBadRequest {
		t.Errorf("a zone that doesn't exist: %d", w.Code)
	}
}

func TestAnEditBetweenAnOccurrencesEndAndTheRollRollsFirst(t *testing.T) {
	x := newFixture(t)
	rule := &hmmaint.Repeat{Interval: 1, Unit: "day", At: "03:00", Minutes: 60, Location: "UTC", StartsOn: "2026-01-01"}
	start := time.Now().Add(-2 * time.Hour).UTC().Truncate(time.Hour)
	win := addWindow(t, x, hmmaint.Window{ID: "series", Name: "nightly", Targets: entities(), Start: start,
		End: start.Add(time.Hour), Repeat: rule})
	// it began and ended; the watcher hasn't applied the end or rolled it on yet
	if err := x.n.Records().AppliedWindow(win.ID, records.PhaseNone, records.PhaseActive); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"name":"nightly 2","reason":"r","targets":[{"modelId":%q}],"repeat":%s,"rev":%d}`,
		shopID, `{"interval":1,"unit":"day","at":"04:00","minutes":60,"location":"UTC","startsOn":"2026-01-01"}`, win.Rev)
	w := request(x, "Viewer", http.MethodPut, "/maintenance/series", body)
	if w.Code != 200 {
		t.Fatalf("edit: %d %s", w.Code, w.Body)
	}
	got, _ := x.n.Records().Window("series")
	if got.Name != "nightly 2" || got.Repeat.At != "04:00" || got.End.Before(time.Now()) || got.Phase == records.PhaseDone {
		t.Errorf("series: %+v", got)
	}
	if n := len(x.n.Records().AllWindows()); n != 2 {
		t.Errorf("%d windows: the series and the occurrence that ran", n)
	}
}

func TestAStopAfterTheRollStillWritesTheNextBandAndRemovesTheOldOne(t *testing.T) {
	ann := &annotations{}
	srv := httptest.NewServer(ann.handler())
	defer srv.Close()
	x := setup(t, options{grafana: grafana.NewClient(srv.URL, "sa", srv.Client())})
	rule := &hmmaint.Repeat{Interval: 1, Unit: "day", At: "03:00", Minutes: 60, Location: "UTC", StartsOn: "2026-01-01"}
	start := time.Now().Add(-2 * time.Hour).UTC().Truncate(time.Hour)
	// an occurrence that never began (no Began) with a band of 7: it leaves no record and the band must go
	win := addWindow(t, x, hmmaint.Window{ID: "series", Name: "nightly", Targets: entities(), Start: start,
		End: start.Add(time.Hour), Repeat: rule})
	win.Annotation, win.Phase = 7, records.PhaseDone
	if err := x.n.Records().PutWindow(win); err != nil {
		t.Fatal(err)
	}
	// the roll is saved, then the plugin stops: no band written, none removed
	series, past, rolled, err := x.n.Records().RollWindow("series", time.Now())
	if err != nil || !rolled || past.ID != "" || series.Unband != 7 || series.Annotation != 0 {
		t.Fatalf("roll: %v %v %+v %+v", err, rolled, series, past)
	}
	if len(ann.calls) != 0 {
		t.Fatalf("calls before the next round: %v", ann.calls)
	}
	// the next start finds it in the stored window and does both
	x.w.Round(context.Background())
	got, _ := x.n.Records().Window("series")
	if got.Unband != 0 || got.Annotation != 42 {
		t.Errorf("after the round: %+v", got)
	}
	if !slices.Contains(ann.calls, "DELETE /api/annotations/7") || len(ann.posts) != 1 {
		t.Errorf("calls %v, posts %d", ann.calls, len(ann.posts))
	}
	// and another round does neither again
	n := len(ann.calls)
	x.w.Round(context.Background())
	if len(ann.calls) != n {
		t.Errorf("another round: %v", ann.calls[n:])
	}
}

func TestAnOccurrenceBeginsOnlyWhenItsStartWasApplied(t *testing.T) {
	x := newFixture(t)
	v := schedule(t, x, repeatingBody("nightly", everyDay()))
	if got, _ := x.n.Records().Window(v.ID); !got.Began {
		t.Error("a running occurrence did not begin")
	}
	// an occurrence the plugin never saw begin: its start and end passed, no phase written
	rule := &hmmaint.Repeat{Interval: 1, Unit: "day", At: "03:00", Minutes: 60, Location: "UTC", StartsOn: "2026-01-01"}
	start := time.Now().Add(-48 * time.Hour).UTC().Truncate(time.Hour)
	addWindow(t, x, hmmaint.Window{ID: "gap", Name: "gap", Targets: entities(), Start: start, End: start.Add(time.Hour), Repeat: rule})
	x.w.Round(context.Background())
	for id, w := range x.n.Records().AllWindows() {
		if w.Series == "gap" {
			t.Errorf("a past record %s for an occurrence nobody saw", id)
		}
	}
}
