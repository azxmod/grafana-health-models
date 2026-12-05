package history

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
)

// dailySource has commitments named in names, whose history is read except for the ones in broken.
type dailySource struct {
	dstest.Source
	names  []string
	broken map[string]bool
}

func (s dailySource) Entities(context.Context, string) ([]healthmodels.Entity, error) {
	obj := 99.0
	out := []healthmodels.Entity{{Name: s.Model}}
	for _, n := range s.names {
		e := healthmodels.Entity{Name: n}
		e.Properties.HealthObjective = &obj
		e.Properties.HealthState = "Degraded"
		out = append(out, e)
	}
	return out, nil
}

func (s dailySource) EntityHistory(_ context.Context, _, name string, from, to time.Time) (string, []healthmodels.Transition, string, error) {
	if s.broken[name] {
		return "", nil, "", errors.New("unreadable")
	}
	mid := from.Add(to.Sub(from) / 2)
	return "Healthy", []healthmodels.Transition{{OccurredAt: mid, PreviousState: "Healthy", NewState: "Degraded"}}, "Degraded", nil
}

func dailyViews(names []string, broken ...string) *Views {
	b := map[string]bool{}
	for _, n := range broken {
		b[n] = true
	}
	src := dailySource{Source: dstest.Source{Prefix: "x/", Model: "shop"}, names: names, broken: b}
	return New(&core.Env{Sources: healthmodels.Sources{src}})
}

func TestDailyStatusFrames(t *testing.T) {
	d := dailyViews([]string{"web", "api", "db"}, "api")
	res := dstest.Query(t, d.Handlers(), `{"queryType":"dailyStatus","modelId":"x/shop","timezone":"Europe/Prague"}`)
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	if len(res.Frames) != 2 {
		t.Fatalf("%d frames, want the two that could be read", len(res.Frames))
	}
	f := res.Frames[0]
	var names []string
	for _, field := range f.Fields {
		names = append(names, field.Name)
	}
	if fmt.Sprint(names) != "[Day State Healthy Degraded Unhealthy Unknown Maintenance]" {
		t.Errorf("fields = %v", names)
	}
	custom, _ := f.Meta.Custom.(map[string]any)
	if custom["row"] != "daily" || custom["entity"] != "db" || custom["state"] != "Degraded" || custom["timezone"] != "Europe/Prague" {
		t.Errorf("meta.custom = %v", custom)
	}
	if dstest.Col(f, "State").Labels["entity"] != "db" {
		t.Errorf("State labels = %v", dstest.Col(f, "State").Labels)
	}
	if n := f.Meta.Notices; len(n) != 1 || n[0].Text != "History could not be read for: api" {
		t.Errorf("notices = %+v", n)
	}
}

func TestDailyStatusCapNotice(t *testing.T) {
	var names []string
	for i := 0; i < 55; i++ {
		names = append(names, fmt.Sprintf("e%02d", i))
	}
	d := dailyViews(names, "e01", "e00")
	res := dstest.Query(t, d.Handlers(), `{"queryType":"dailyStatus","modelId":"x/shop"}`)
	if res.Error != nil || len(res.Frames) != maxDailyRows-2 {
		t.Fatalf("%d frames, err %v", len(res.Frames), res.Error)
	}
	n := res.Frames[0].Meta.Notices
	if len(n) != 2 || n[0].Text != "Showing 50 entities; 5 more are left out." || n[1].Text != "History could not be read for: e00, e01" {
		t.Errorf("notices = %+v", n)
	}
}

// When no history can be read, the notice rides on an empty frame.
func TestDailyStatusAllFailing(t *testing.T) {
	d := dailyViews([]string{"web"}, "web")
	res := dstest.Query(t, d.Handlers(), `{"queryType":"dailyStatus","modelId":"x/shop"}`)
	if res.Error != nil || len(res.Frames) != 1 || res.Frames[0].Fields != nil && len(res.Frames[0].Fields) != 0 {
		t.Fatalf("frames = %+v, err %v", res.Frames, res.Error)
	}
	if n := res.Frames[0].Meta.Notices; len(n) != 1 || n[0].Text != "History could not be read for: web" {
		t.Errorf("notices = %+v", n)
	}
}

func TestDailyTimesAcrossMidnightAndPartialDays(t *testing.T) {
	from := time.Date(2026, 11, 10, 18, 0, 0, 0, time.UTC)
	to := time.Date(2026, 11, 12, 6, 0, 0, 0, time.UTC)
	// Maintenance from 22:00 to 03:00 across midnight
	maint := []states.Interval{{From: time.Date(2026, 11, 10, 22, 0, 0, 0, time.UTC), To: time.Date(2026, 11, 11, 3, 0, 0, 0, time.UTC)}}
	days := dailyTimes(from, to, time.UTC, "Healthy", nil, nil, maint)
	if len(days) != 3 {
		t.Fatalf("%d days", len(days))
	}
	if days[0].Maintenance != 2*time.Hour || days[1].Maintenance != 3*time.Hour || days[2].Maintenance != 0 {
		t.Errorf("maintenance = %v %v %v", days[0].Maintenance, days[1].Maintenance, days[2].Maintenance)
	}
	// The first day is partial (18:00 on), a whole day is 24 h, the last day stops at the range's end
	if days[0].States["Healthy"] != 6*time.Hour || days[1].States["Healthy"] != 24*time.Hour || days[2].States["Healthy"] != 6*time.Hour {
		t.Errorf("healthy = %v %v %v", days[0].States["Healthy"], days[1].States["Healthy"], days[2].States["Healthy"])
	}
}

// History that starts inside the range: Unknown before its first record, then the recorded states.
func TestDailyTimesHistoryStartsInsideRange(t *testing.T) {
	from := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	to := from.Add(48 * time.Hour)
	first := from.Add(30 * time.Hour)
	days := dailyTimes(from, to, time.UTC, "", []healthmodels.Transition{{OccurredAt: first, NewState: "Unhealthy"}}, nil, nil)
	if days[0].States["Unknown"] != 24*time.Hour || days[0].worst() != "Unknown" {
		t.Errorf("day 1 = %v, %s", days[0].States, days[0].worst())
	}
	if days[1].States["Unknown"] != 6*time.Hour || days[1].States["Unhealthy"] != 18*time.Hour || days[1].worst() != "Unhealthy" {
		t.Errorf("day 2 = %v, %s", days[1].States, days[1].worst())
	}
}

// A last day that is only partly over (the range ends now): the states add up to the part that has passed.
func TestDailyTimesPartialLastDay(t *testing.T) {
	from := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 11, 12, 9, 30, 0, 0, time.UTC)
	trs := []healthmodels.Transition{{OccurredAt: time.Date(2026, 11, 12, 8, 0, 0, 0, time.UTC), NewState: "Degraded"}}
	days := dailyTimes(from, to, time.UTC, "Healthy", trs, nil, nil)
	last := days[len(days)-1]
	if last.States["Healthy"] != 8*time.Hour || last.States["Degraded"] != 90*time.Minute {
		t.Errorf("last day = %v", last.States)
	}
	if last.worst() != "Degraded" {
		t.Errorf("worst = %s", last.worst())
	}
}
