package history

import (
	"fmt"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
)

func sum(days []dayTimes) states.StateTimes {
	total := states.StateTimes{}
	for _, d := range days {
		for s, t := range d.States {
			total[s] += t
		}
	}
	return total
}

// A flapping entity (thousands of changes) over 400 days: the days add up to what StateDurations finds for the
// range, and the sweep is one pass, so it takes milliseconds.
func TestDailyTimesFlapping400Days(t *testing.T) {
	to := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	from := to.AddDate(0, 0, -400)
	var trs []healthmodels.Transition
	state := "Healthy"
	for at := from.Add(7 * time.Minute); at.Before(to); at = at.Add(97 * time.Minute) {
		next := map[string]string{"Healthy": "Degraded", "Degraded": "Unhealthy", "Unhealthy": "Healthy"}[state]
		trs = append(trs, healthmodels.Transition{OccurredAt: at, PreviousState: state, NewState: next})
		state = next
	}
	if len(trs) < 5000 {
		t.Fatalf("only %d changes", len(trs))
	}
	maint := []states.Interval{{From: from.Add(100 * time.Hour), To: from.Add(130 * time.Hour)}}
	start := time.Now()
	days := dailyTimes(from, to, time.UTC, "Healthy", trs, nil, maint)
	if took := time.Since(start); took > time.Second {
		t.Errorf("took %v for %d changes", took, len(trs))
	}
	if len(days) != 401 {
		t.Errorf("days = %d, want 401", len(days))
	}
	want := states.StateDurations(from, to, "Healthy", trs, nil)
	got := sum(days)
	for _, s := range []string{"Healthy", "Degraded", "Unhealthy"} {
		if got[s] != want[s] {
			t.Errorf("%s = %v, want %v", s, got[s], want[s])
		}
	}
	var m time.Duration
	for _, d := range days {
		m += d.Maintenance
	}
	if m != 30*time.Hour {
		t.Errorf("maintenance = %v, want 30h", m)
	}
}

// A day lasts from one local midnight to the next: 23 and 25 hours across Prague's clock changes.
func TestDailyTimesDaylightSaving(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Prague")
	if err != nil {
		t.Skip(err)
	}
	for name, c := range map[string]struct {
		from  time.Time
		hours time.Duration
	}{
		"spring forward": {time.Date(2026, 3, 28, 12, 0, 0, 0, loc), 23},
		"fall back":      {time.Date(2026, 10, 24, 12, 0, 0, 0, loc), 25},
	} {
		days := dailyTimes(c.from, c.from.AddDate(0, 0, 3), loc, "Healthy", nil, nil, nil)
		if len(days) != 4 {
			t.Fatalf("%s: %d days", name, len(days))
		}
		if got := days[1].End.Sub(days[1].Start); got != c.hours*time.Hour {
			t.Errorf("%s: the day lasts %v, want %vh", name, got, c.hours)
		}
		if days[1].States["Healthy"] != c.hours*time.Hour {
			t.Errorf("%s: healthy %v", name, days[1].States["Healthy"])
		}
		if h, m, _ := days[1].Start.Clock(); h != 0 || m != 0 {
			t.Errorf("%s: day starts at %v", name, days[1].Start)
		}
	}
}

// Maintenance left out of the objective (a custom model) leaves the day's states like Achieved's;
// otherwise the states keep it, and the maintenance seconds are there either way.
func TestDailyTimesMaintenance(t *testing.T) {
	from := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)
	trs := []healthmodels.Transition{
		{OccurredAt: from.Add(10 * time.Hour), NewState: "Unhealthy"},
		{OccurredAt: from.Add(12 * time.Hour), NewState: "Healthy"},
	}
	maint := []states.Interval{{From: from.Add(11 * time.Hour), To: from.Add(13 * time.Hour)}}

	left := dailyTimes(from, to, time.UTC, "Healthy", trs, maint, maint)
	if len(left) != 1 || left[0].States["Unhealthy"] != time.Hour || left[0].Maintenance != 2*time.Hour {
		t.Fatalf("left out: %+v", left)
	}
	wantTimes := states.StateDurations(from, to, "Healthy", trs, maint)
	if a, _ := wantTimes.Achieved(); a != 95.45 {
		t.Errorf("Achieved = %v: the test's figure is off", a)
	}

	kept := dailyTimes(from, to, time.UTC, "Healthy", trs, nil, maint)
	if kept[0].States["Unhealthy"] != 2*time.Hour || kept[0].Maintenance != 2*time.Hour {
		t.Fatalf("kept: %+v", kept)
	}
	if kept[0].worst() != "Unhealthy" {
		t.Errorf("worst = %s", kept[0].worst())
	}
	// A day that maintenance covers entirely has no known time
	all := dailyTimes(from, to, time.UTC, "Healthy", nil, []states.Interval{{From: from, To: to}}, nil)
	if all[0].worst() != "Unknown" {
		t.Errorf("a day left out is %s", all[0].worst())
	}
}

func TestDailyEntitiesCap(t *testing.T) {
	var entities []healthmodels.Entity
	for i := 0; i < 60; i++ {
		e := healthmodels.Entity{Name: fmt.Sprintf("e%02d", i)}
		if i < 55 {
			obj := 99.0
			e.Properties.HealthObjective = &obj
		}
		entities = append(entities, e)
	}
	q := core.Query{ModelID: "custom/shop"}
	rows, over := dailyEntities(q, entities, nil)
	if len(rows) != maxDailyRows || over != 5 {
		t.Errorf("commitments: %d rows, %d over", len(rows), over)
	}
	no := false
	q.OnlyCommitments = &no
	if rows, over = dailyEntities(q, entities, nil); len(rows) != maxDailyRows || over != 10 {
		t.Errorf("every entity: %d rows, %d over", len(rows), over)
	}
	q.Entities = []string{"e57", "e01"}
	rows, over = dailyEntities(q, entities, nil)
	if len(rows) != 2 || over != 0 {
		t.Errorf("chosen: %d rows, %d over", len(rows), over)
	}
	if loc := dailyLocation("Nowhere/Land"); loc != time.UTC {
		t.Errorf("unknown zone = %v", loc)
	}
	if loc := dailyLocation("Europe/Prague"); loc.String() != "Europe/Prague" {
		t.Errorf("zone = %v", loc)
	}
}
