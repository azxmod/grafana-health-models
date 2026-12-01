package db

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func openFacts(t *testing.T) *DB {
	t.Helper()
	d, err := Open(context.Background(), Config{SQLitePath: filepath.Join(t.TempDir(), SQLiteFile)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func TestFlappingCountsTheChangesInTheWindow(t *testing.T) {
	ctx := context.Background()
	d := openFacts(t)
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	var ts []Transition
	states := []string{Healthy, Unhealthy}
	for i := range 8 {
		ts = append(ts, Transition{Model: "m", Entity: "web", At: now.Add(-time.Duration(i+1) * 5 * time.Minute), Previous: states[i%2], New: states[(i+1)%2]})
	}
	// two changes, and one older than the window
	ts = append(ts,
		Transition{Model: "m", Entity: "db", At: now.Add(-time.Minute), Previous: Healthy, New: Degraded},
		Transition{Model: "m", Entity: "db", At: now.Add(-2 * time.Minute), Previous: Degraded, New: Healthy},
		Transition{Model: "other", Entity: "web", At: now.Add(-3 * time.Hour), Previous: Healthy, New: Degraded})
	if err := d.RecordTransitions(ctx, ts); err != nil {
		t.Fatal(err)
	}
	got, err := d.Flapping(ctx, now.Add(-time.Hour), 6)
	if err != nil || len(got) != 1 || got[0].Model != "m" || got[0].Entity != "web" || got[0].Changes != 8 || !got[0].First.Equal(now.Add(-40*time.Minute)) || !got[0].Last.Equal(now.Add(-5*time.Minute)) {
		t.Fatalf("flapping = %+v, %v", got, err)
	}
	if got, _ := d.Flapping(ctx, now.Add(-time.Hour), 2); len(got) != 2 || got[0].Entity != "web" || got[1].Entity != "db" {
		t.Errorf("flapping at 2 = %+v", got)
	}
}

func TestOldestHistory(t *testing.T) {
	ctx := context.Background()
	d := openFacts(t)
	if _, ok, err := d.OldestHistory(ctx); ok || err != nil {
		t.Fatalf("an empty history has an oldest: %v %v", ok, err)
	}
	at := time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC)
	_ = d.RecordTransitions(ctx, []Transition{
		{Model: "m", Entity: "a", At: at.Add(time.Hour), Previous: Healthy, New: Degraded},
		{Model: "m", Entity: "b", At: at, Previous: Healthy, New: Degraded},
	})
	if got, ok, err := d.OldestHistory(ctx); err != nil || !ok || !got.Equal(at) {
		t.Errorf("oldest = %v %v %v", got, ok, err)
	}
}

// The window and the oldest are read through the index on occurred_at, not by scanning every model's rows.
func TestFactsUseTheTimeIndex(t *testing.T) {
	d := openFacts(t)
	if d.engine != SQLite {
		t.Skip("the plan is read on SQLite")
	}
	for query, args := range map[string][]any{
		`SELECT model_id, entity_id, COUNT(*), MIN(occurred_at), MAX(occurred_at) FROM hm_history` + d.engine.viaTimeIndex() + ` WHERE occurred_at > ? GROUP BY model_id, entity_id`: {0},
		`SELECT MIN(occurred_at) FROM hm_history`: nil,
	} {
		rows, err := d.sql.Query("EXPLAIN QUERY PLAN "+query, args...)
		if err != nil {
			t.Fatal(err)
		}
		var plan string
		for rows.Next() {
			var a, b, c int
			var detail string
			if err := rows.Scan(&a, &b, &c, &detail); err != nil {
				t.Fatal(err)
			}
			plan += detail + "\n"
		}
		rows.Close()
		if !strings.Contains(plan, "hm_history_occurred_at") {
			t.Errorf("%s\nplan: %s", query, plan)
		}
	}
}
