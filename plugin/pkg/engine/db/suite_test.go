package db

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

// runSuite is the tests every engine passes. cfg is an empty database of the engine; each test uses model IDs
// of its own, so they share it.
func runSuite(t *testing.T, cfg Config) {
	ctx := context.Background()
	d, err := Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })

	t.Run("version", func(t *testing.T) {
		v, err := d.SchemaVersion(ctx)
		if err != nil || v != 21 {
			t.Fatalf("version %d, %v", v, err)
		}
	})

	t.Run("reopen is a no-op", func(t *testing.T) {
		d2, err := Open(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer d2.Close()
		if v, _ := d2.SchemaVersion(ctx); v != 21 {
			t.Fatalf("version %d", v)
		}
		var n int
		if err := d2.sql.QueryRow("SELECT COUNT(*) FROM hm_schema_migrations").Scan(&n); err != nil || n != 21 {
			t.Fatalf("rows %d, %v", n, err)
		}
	})

	t.Run("incident numbers are running and stable", func(t *testing.T) { incidentNumbersTest(t, d) })
	t.Run("open incidents", func(t *testing.T) { openIncidentsTest(t, d) })

	t.Run("settled reads", func(t *testing.T) { settledTest(t, d) })

	t.Run("timeline prunes in chunks", func(t *testing.T) { timelineChunksTest(t, d) })

	t.Run("record and read", func(t *testing.T) {
		m := "m-read"
		err := d.RecordTransitions(ctx, []Transition{
			{m, "web", t0, "", Healthy, ""},
			{m, "web", t0.Add(time.Hour), Healthy, Unhealthy, "Latency"},
			{m, "db", t0.Add(30 * time.Minute), Healthy, Degraded, ""},
			{"other", "web", t0.Add(time.Minute), "", Healthy, ""},
		})
		if err != nil {
			t.Fatal(err)
		}
		got, err := d.Transitions(ctx, m, "web", t0.Add(-time.Second), t0.Add(2*time.Hour))
		if err != nil || len(got) != 2 || got[0].New != Healthy || got[1].New != Unhealthy || got[1].Reason != "Latency" {
			t.Fatalf("transitions %+v, %v", got, err)
		}
		if !got[0].At.Equal(t0) || got[0].At.Location() != time.UTC {
			t.Fatalf("transition %+v", got[0])
		}
		// from is exclusive, to inclusive.
		got, _ = d.Transitions(ctx, m, "web", t0, t0.Add(time.Hour))
		if len(got) != 1 || got[0].New != Unhealthy {
			t.Fatalf("window %+v", got)
		}
		last, ok, err := d.LastTransition(ctx, m, "web", t0.Add(30*time.Minute))
		if err != nil || !ok || last.New != Healthy {
			t.Fatalf("last %+v %v %v", last, ok, err)
		}
		if _, ok, _ := d.LastTransition(ctx, m, "web", t0.Add(-time.Second)); ok {
			t.Fatal("a state before the first")
		}
		all, err := d.LastStates(ctx, m)
		if err != nil || len(all) != 2 || all["web"].New != Unhealthy || all["db"].New != Degraded {
			t.Fatalf("last states %+v %v", all, err)
		}
	})

	t.Run("idempotent", func(t *testing.T) {
		m := "m-idem"
		c := Transition{m, "e", t0, "", Degraded, ""}
		for i := 0; i < 3; i++ {
			if err := d.RecordTransitions(ctx, []Transition{c}); err != nil {
				t.Fatal(err)
			}
		}
		// Same instant, another state: the first stays.
		c.New = Healthy
		if err := d.RecordTransitions(ctx, []Transition{c, {m, "e", t0.Add(time.Second), Degraded, Unknown, ""}}); err != nil {
			t.Fatal(err)
		}
		got, _ := d.Transitions(ctx, m, "e", t0.Add(-time.Hour), t0.Add(time.Hour))
		if len(got) != 2 || got[0].New != Degraded {
			t.Fatalf("%+v", got)
		}
	})

	t.Run("signal points", func(t *testing.T) {
		m := "m-sig"
		v := 12.5
		err := d.RecordSignalPoints(ctx, []SignalPoint{
			{m, "web", "latency", t0, Healthy, &v, ""},
			{m, "web", "latency", t0.Add(time.Hour), Unhealthy, nil, "no data"},
			{m, "web", "errors", t0.Add(time.Minute), Degraded, &v, ""},
		})
		if err != nil {
			t.Fatal(err)
		}
		_ = d.RecordSignalPoints(ctx, []SignalPoint{{m, "web", "latency", t0, Unhealthy, nil, ""}})
		got, err := d.SignalPoints(ctx, m, "web", "latency", t0.Add(-time.Second), t0.Add(2*time.Hour))
		if err != nil || len(got) != 2 || got[0].State != Healthy || got[0].Value == nil || *got[0].Value != 12.5 || got[1].Value != nil || got[1].Context != "no data" {
			t.Fatalf("%+v %v", got, err)
		}
		last, ok, _ := d.LastSignalPoint(ctx, m, "web", "latency", t0.Add(time.Minute))
		if !ok || last.State != Healthy {
			t.Fatalf("%+v", last)
		}
		all, err := d.LastSignalStates(ctx, m)
		if err != nil || all["web"]["latency"].State != Unhealthy || all["web"]["errors"].State != Degraded {
			t.Fatalf("%+v %v", all, err)
		}
	})

	t.Run("entities", func(t *testing.T) {
		m := "m-ent"
		o := 99.0
		if err := d.SeenEntities(ctx, []Entity{{Model: m, ID: "web", DisplayName: "Web", Objective: &o, Parent: "root", FirstSeen: t0, LastSeen: t0.Add(time.Minute)}}); err != nil {
			t.Fatal(err)
		}
		// Later sighting: the name changes, first_seen only moves back, last_seen only forward.
		_ = d.SeenEntities(ctx, []Entity{{Model: m, ID: "web", DisplayName: "Web shop", FirstSeen: t0.Add(time.Hour), LastSeen: t0.Add(time.Hour)},
			{Model: m, ID: "db", DisplayName: "DB", FirstSeen: t0, LastSeen: t0}})
		_ = d.SeenEntities(ctx, []Entity{{Model: m, ID: "web", DisplayName: "Web shop", FirstSeen: t0.Add(-time.Hour), LastSeen: t0.Add(5 * time.Minute)}})
		es, err := d.Entities(ctx, m)
		if err != nil || len(es) != 2 {
			t.Fatalf("%+v %v", es, err)
		}
		w := es["web"]
		if w.DisplayName != "Web shop" || w.Objective != nil || !w.FirstSeen.Equal(t0.Add(-time.Hour)) || !w.LastSeen.Equal(t0.Add(time.Hour)) {
			t.Fatalf("%+v", w)
		}
		at, ok, err := d.LastSeen(ctx, m)
		if err != nil || !ok || !at.Equal(t0.Add(time.Hour)) {
			t.Fatalf("%v %v %v", at, ok, err)
		}
		if _, ok, _ := d.LastSeen(ctx, "nobody"); ok {
			t.Fatal("last seen of an unknown model")
		}
	})

	t.Run("prune keeps the state the window starts in", func(t *testing.T) {
		m := "m-prune"
		_ = d.RecordTransitions(ctx, []Transition{
			{m, "a", t0, "", Healthy, ""}, {m, "a", t0.Add(time.Hour), Healthy, Degraded, ""}, {m, "a", t0.Add(10 * time.Hour), Degraded, Healthy, ""},
			{m, "b", t0, "", Healthy, ""},
		})
		_ = d.RecordSignalPoints(ctx, []SignalPoint{{m, "a", "s", t0, Healthy, nil, ""}, {m, "a", "s", t0.Add(time.Hour), Degraded, nil, ""}})
		n, err := d.Prune(ctx, t0.Add(5*time.Hour))
		if err != nil || n < 2 { // the other tests' old rows go too
			t.Fatalf("pruned %d, %v", n, err)
		}
		got, _ := d.Transitions(ctx, m, "a", t0.Add(-time.Hour), t0.Add(20*time.Hour))
		if len(got) != 2 || got[0].New != Degraded {
			t.Fatalf("%+v", got)
		}
		if _, ok, _ := d.LastTransition(ctx, m, "b", t0.Add(6*time.Hour)); !ok {
			t.Fatal("an entity that did not change lost its state")
		}
		if _, ok, _ := d.LastSignalPoint(ctx, m, "a", "s", t0.Add(6*time.Hour)); !ok {
			t.Fatal("the signal lost its state")
		}
	})

	t.Run("prune moves first_seen to the cut and forgets entities not seen since", func(t *testing.T) {
		m := "m-prune-ent"
		cut := t0.Add(1000 * time.Hour)
		_ = d.SeenEntities(ctx, []Entity{
			{Model: m, ID: "live", FirstSeen: t0, LastSeen: cut.Add(time.Hour), ReconciledAt: cut.Add(30 * time.Minute)},
			{Model: m, ID: "gone", FirstSeen: t0, LastSeen: t0.Add(time.Hour)},
		})
		_ = d.RecordTransitions(ctx, []Transition{{m, "gone", t0, "", Healthy, ""}, {m, "live", t0, "", Healthy, ""}})
		if _, err := d.Prune(ctx, cut); err != nil {
			t.Fatal(err)
		}
		es, _ := d.Entities(ctx, m)
		if len(es) != 1 || !es["live"].FirstSeen.Equal(cut) || !es["live"].ReconciledAt.Equal(cut.Add(30*time.Minute)) {
			t.Fatalf("%+v", es)
		}
		if _, ok, _ := d.LastTransition(ctx, m, "gone", cut); ok {
			t.Fatal("the rows of an entity that is gone stay")
		}
		if _, ok, _ := d.LastTransition(ctx, m, "live", cut); !ok {
			t.Fatal("the live entity lost its state")
		}
		if e, ok, _ := d.EntityRow(ctx, m, "live"); !ok || e.ID != "live" {
			t.Fatalf("%+v %v", e, ok)
		}
	})

	t.Run("prune in chunks keeps each key's newest old row", func(t *testing.T) {
		cut := t0.Add(3000 * time.Hour)
		var es []Entity
		var trs []Transition
		var pts []SignalPoint
		for _, m := range []string{"m-chunk-a", "m-chunk-b"} {
			for i := 0; i < pruneEntities*2+7; i++ {
				id := fmt.Sprintf("e%03d", i)
				es = append(es, Entity{Model: m, ID: id, FirstSeen: t0, LastSeen: cut.Add(time.Hour)})
				for h := 0; h < 4; h++ { // two older than the cut, two not
					at := t0.Add(time.Duration(2998+h) * time.Hour)
					trs = append(trs, Transition{m, id, at, Healthy, Degraded, ""})
					pts = append(pts, SignalPoint{m, id, "s", at, Healthy, nil, ""}, SignalPoint{m, id, "t", at, Healthy, nil, ""})
				}
			}
		}
		if err := d.SeenEntities(ctx, es); err != nil {
			t.Fatal(err)
		}
		_ = d.RecordTransitions(ctx, trs)
		_ = d.RecordSignalPoints(ctx, pts)
		if _, err := d.Prune(ctx, cut); err != nil {
			t.Fatal(err)
		}
		for _, m := range []string{"m-chunk-a", "m-chunk-b"} {
			for _, id := range []string{"e000", "e049", "e050", "e106"} {
				got, _ := d.Transitions(ctx, m, id, t0, t0.Add(4000*time.Hour))
				if len(got) != 3 || !got[0].At.Equal(t0.Add(2999*time.Hour)) {
					t.Fatalf("%s %s: %+v", m, id, got)
				}
				sp, _ := d.SignalPoints(ctx, m, id, "t", t0, t0.Add(4000*time.Hour))
				if len(sp) != 3 {
					t.Fatalf("%s %s signal: %+v", m, id, sp)
				}
			}
		}
	})

	t.Run("prune deletes the gone entities in batches", func(t *testing.T) {
		m := "m-gone"
		cut := t0.Add(5000 * time.Hour)
		var es []Entity
		var trs []Transition
		for i := 0; i < pruneGone*2+3; i++ {
			id := fmt.Sprintf("g%03d", i)
			es = append(es, Entity{Model: m, ID: id, FirstSeen: t0, LastSeen: t0.Add(time.Hour)})
			trs = append(trs, Transition{m, id, t0, "", Healthy, ""})
		}
		_ = d.SeenEntities(ctx, es)
		_ = d.RecordTransitions(ctx, trs)
		n, err := d.Prune(ctx, cut)
		if err != nil || n < int64(len(trs)) {
			t.Fatalf("pruned %d, %v", n, err)
		}
		if got, _ := d.Entities(ctx, m); len(got) != 0 {
			t.Fatalf("%d entities stay", len(got))
		}
	})

	t.Run("seen entities in one upsert: min first, max last, later name", func(t *testing.T) {
		m := "m-upsert"
		var es []Entity
		for i := 0; i < seenBatch+20; i++ { // more than one statement
			es = append(es, Entity{Model: m, ID: fmt.Sprintf("u%04d", i), DisplayName: "one", FirstSeen: t0, LastSeen: t0.Add(time.Hour)})
		}
		if err := d.SeenEntities(ctx, es); err != nil {
			t.Fatal(err)
		}
		// the same key twice in a batch, a known entity moving both ways at once
		o := 50.0
		err := d.SeenEntities(ctx, []Entity{
			{Model: m, ID: "u0000", DisplayName: "two", FirstSeen: t0.Add(time.Hour), LastSeen: t0.Add(3 * time.Hour)},
			{Model: m, ID: "u0000", DisplayName: "three", Objective: &o, Parent: "p", FirstSeen: t0.Add(-time.Hour), LastSeen: t0.Add(2 * time.Hour)},
			{Model: m, ID: "u0001", DisplayName: "late", FirstSeen: t0.Add(time.Hour), LastSeen: t0},
		})
		if err != nil {
			t.Fatal(err)
		}
		got, _ := d.Entities(ctx, m)
		if len(got) != seenBatch+20 {
			t.Fatalf("%d entities", len(got))
		}
		a := got["u0000"]
		if a.DisplayName != "three" || a.Objective == nil || *a.Objective != 50 || a.Parent != "p" || !a.FirstSeen.Equal(t0.Add(-time.Hour)) || !a.LastSeen.Equal(t0.Add(3*time.Hour)) {
			t.Fatalf("%+v", a)
		}
		if b := got["u0001"]; b.DisplayName != "late" || !b.FirstSeen.Equal(t0) || !b.LastSeen.Equal(t0.Add(time.Hour)) {
			t.Fatalf("%+v", b)
		}
	})

	t.Run("ids are case sensitive and opaque", func(t *testing.T) {
		id := "/subscriptions/X/Resource Groups/é?'\";--"
		_ = d.RecordTransitions(ctx, []Transition{{id, "e", t0, "", Healthy, ""}})
		if got, _ := d.Transitions(ctx, id, "e", t0.Add(-time.Hour), t0.Add(time.Hour)); len(got) != 1 {
			t.Fatalf("%+v", got)
		}
		if got, _ := d.Transitions(ctx, "/subscriptions/x/resource groups/é?'\";--", "e", t0.Add(-time.Hour), t0.Add(time.Hour)); len(got) != 0 {
			t.Fatalf("case folded: %+v", got)
		}
	})

	t.Run("rejects bad rows, all or none", func(t *testing.T) {
		m := "m-bad"
		err := d.RecordTransitions(ctx, []Transition{{m, "e", t0, "", Healthy, ""}, {m, "e", t0.Add(time.Second), "", "Fine", ""}})
		if err == nil {
			t.Fatal("accepted a state that does not exist")
		}
		if got, _ := d.Transitions(ctx, m, "e", t0.Add(-time.Hour), t0.Add(time.Hour)); len(got) != 0 {
			t.Fatalf("partly stored: %+v", got)
		}
		if d.RecordTransitions(ctx, []Transition{{"", "e", t0, "", Healthy, ""}}) == nil {
			t.Fatal("accepted no model")
		}
	})

	t.Run("sub-millisecond order", func(t *testing.T) {
		m := "m-us"
		_ = d.RecordTransitions(ctx, []Transition{
			{m, "e", t0.Add(1 * time.Microsecond), "", Healthy, ""},
			{m, "e", t0.Add(2 * time.Microsecond), Healthy, Degraded, ""},
		})
		c, _, _ := d.LastTransition(ctx, m, "e", t0.Add(3*time.Microsecond))
		if c.New != Degraded {
			t.Fatalf("%+v", c)
		}
	})
}

// concurrentOpen starts several instances on one empty database at once: the migrations run once and all succeed.
func concurrentOpen(t *testing.T, cfg Config) {
	ctx := context.Background()
	const n = 6
	var wg sync.WaitGroup
	dbs := make([]*DB, n)
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dbs[i], errs[i] = Open(ctx, cfg)
		}()
	}
	wg.Wait()
	for i := range dbs {
		if errs[i] != nil {
			t.Fatalf("instance %d: %v", i, errs[i])
		}
		defer dbs[i].Close()
	}
	var rows int
	if err := dbs[0].sql.QueryRow("SELECT COUNT(*) FROM hm_schema_migrations").Scan(&rows); err != nil || rows != 21 {
		t.Fatalf("migrations recorded %d times, %v", rows, err)
	}
}
