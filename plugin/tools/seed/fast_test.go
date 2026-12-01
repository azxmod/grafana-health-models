package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/features/devseed"
)

var fastNow = time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)

func TestFastPlanCoversEveryKindOfIncident(t *testing.T) {
	p := fastPlan(fastNow, 7, "fast", "1")
	kinds := map[string]bool{}
	for _, a := range p.Alerts {
		for _, e := range a.Events {
			kinds[e.Kind] = true
			if e.Kind == "recovered" && e.Detail["noticedLate"] == true {
				kinds["noticed late"] = true
			}
			if e.Kind == "closed" {
				kinds["closed "+e.Detail["why"].(string)] = true
			}
			if e.Kind == "unmuted" && e.Detail["resolved"] == true {
				kinds["unmuted by resolve"] = true
			}
			if e.Kind == "unmuted" && e.Detail["expired"] == true {
				kinds["mute ran out"] = true
			}
		}
	}
	for _, k := range []string{"fired", "state", "posted", "updated", "muted", "unmuted", "held", "released", "resolved", "recovered",
		"flapping", "back", "closed paused", "closed off", "noticed late", "unmuted by resolve", "mute ran out"} {
		if !kinds[k] {
			t.Errorf("no %q in the plan", k)
		}
	}
	if len(p.Windows) < 3 || len(p.Cards) != 2 || len(p.Transitions) == 0 || len(p.Signals) == 0 {
		t.Errorf("windows %d, cards %d, transitions %d, signals %d", len(p.Windows), len(p.Cards), len(p.Transitions), len(p.Signals))
	}
	// the window that holds an alert back is the one the held event names
	names := map[string]bool{}
	for _, w := range p.Windows {
		names[w.Name] = true
		if !w.End.After(w.Start) || w.End.After(fastNow) {
			t.Errorf("window %q runs %v to %v", w.Name, w.Start, w.End)
		}
	}
	for _, a := range p.Alerts {
		for _, e := range a.Events {
			if e.Kind == "held" && !names[e.Detail["name"].(string)] {
				t.Errorf("held by a window %q the plan lacks", e.Detail["name"])
			}
		}
	}
}

func TestFastPlanIsDatedInsideTheDaysAndOrdered(t *testing.T) {
	for _, days := range []int{1, 3, 7, 30} {
		p := fastPlan(fastNow, days, "fast", "")
		from, to := fastNow.Add(-time.Duration(days)*24*time.Hour), fastNow.Add(-time.Hour)
		var spans [][2]time.Time
		for _, a := range p.Alerts {
			if a.Fired.Before(from) || a.Fired.Nanosecond() != 0 {
				t.Errorf("%d days: fired %v", days, a.Fired)
			}
			last := a.Fired
			for _, e := range a.Events {
				if e.At.Before(last) || e.At.After(to) {
					t.Errorf("%d days: %s at %v is out of order or after %v", days, e.Kind, e.At, to)
				}
				last = e.At
			}
			spans = append(spans, [2]time.Time{a.Fired, last})
		}
		slices.SortFunc(spans, func(a, b [2]time.Time) int { return a[0].Compare(b[0]) })
		for i := 1; i < len(spans); i++ {
			if spans[i][0].Before(spans[i-1][1].Add(db2min)) {
				t.Errorf("%d days: incidents overlap or touch: %v and %v", days, spans[i-1], spans[i])
			}
		}
	}
}

// db2min is the gap under which the database joins two incidents of an entity (db.IncidentGap); the plan keeps all apart.
const db2min = 3 * time.Minute

func TestFastPlanHistoryChainsPerEntity(t *testing.T) {
	p := fastPlan(fastNow, 7, "fast", "")
	last := map[string]string{}
	at := map[string]time.Time{}
	for _, tr := range p.Transitions {
		if tr.Previous != last[tr.Entity] {
			t.Errorf("%s at %v: from %q, but it was %q", tr.Entity, tr.At, tr.Previous, last[tr.Entity])
		}
		if !tr.At.After(at[tr.Entity]) {
			t.Errorf("%s: two changes at %v", tr.Entity, tr.At)
		}
		last[tr.Entity], at[tr.Entity] = tr.New, tr.At
	}
	for e, s := range last {
		if s != "Healthy" {
			t.Errorf("%s ends %s: the evaluator would find a past incident still open", e, s)
		}
	}
	if _, ok := last[fastRoot]; !ok {
		t.Error("the model's root has no history")
	}
}

func TestFastPlanCardsAreNamedOnePerIncident(t *testing.T) {
	p := fastPlan(fastNow, 7, "fast", "7")
	refs := map[string]bool{}
	for _, c := range p.Cards {
		if refs[c.Ref] || c.Team != "7" || c.Ref == "" {
			t.Errorf("card %+v", c)
		}
		refs[c.Ref] = true
	}
	for _, a := range p.Alerts {
		for _, e := range a.Events {
			if e.Team != "7" || e.Card != strconv.FormatInt(a.Fired.Unix(), 10) {
				t.Errorf("event %s: team %q card %q", e.Kind, e.Team, e.Card)
			}
		}
	}
}

func TestFastSaysWhenTheGrafanaHasNoSeedResource(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	var out, errs bytes.Buffer
	for _, args := range [][]string{{"-fast"}, {"-fast", "-clear"}} {
		err := run(context.Background(), append(args, "-grafana", srv.URL), &out, &errs)
		if err == nil || !strings.Contains(err.Error(), "dev_seed") {
			t.Errorf("%v: %v", args, err)
		}
	}
	if err := run(context.Background(), []string{"-fast", "-real"}, &out, &errs); err == nil {
		t.Error("-real is gone")
	}
}

func TestFastPostsThePlanAndClearsByTag(t *testing.T) {
	var posted devseed.Plan
	var deleted []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/teams"):
			_, _ = w.Write([]byte(`[{"id":"3","name":"Platform team"},{"id":"1","name":"Application team"}]`))
		case r.Method == http.MethodPost:
			_ = json.NewDecoder(r.Body).Decode(&posted)
			_, _ = w.Write([]byte(`{"alerts":12,"events":50}`))
		case r.Method == http.MethodDelete:
			deleted = append(deleted, r.URL.RawQuery)
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()
	var out, errs bytes.Buffer
	if err := run(context.Background(), []string{"-fast", "-days", "3", "-tag", "mine", "-grafana", srv.URL}, &out, &errs); err != nil {
		t.Fatal(err)
	}
	if posted.Tag != "mine" || len(posted.Alerts) == 0 || posted.Alerts[0].Events[0].Team != "1" {
		t.Errorf("posted tag %q, %d alerts", posted.Tag, len(posted.Alerts))
	}
	if posted.Alerts[0].Fired.Before(time.Now().Add(-3*24*time.Hour - time.Minute)) {
		t.Errorf("-days 3 dated %v", posted.Alerts[0].Fired)
	}
	for _, args := range [][]string{{"-fast", "-clear"}, {"-fast", "-clear", "-tag", "mine"}} {
		if err := run(context.Background(), append(args, "-grafana", srv.URL), &out, &errs); err != nil {
			t.Fatal(err)
		}
	}
	if len(deleted) != 2 || deleted[0] != "" || deleted[1] != "tag=mine" {
		t.Errorf("deletes %q", deleted)
	}
	if err := run(context.Background(), []string{"-clear"}, &out, &errs); err == nil {
		t.Error("-clear without -fast was accepted")
	}
}
