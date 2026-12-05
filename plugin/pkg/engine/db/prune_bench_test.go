package db

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestMeasurePrune times SeenEntities and Prune on a generated dataset (models x entities x history); it runs with
// AZXMOD_MEASURE=models,entities,days and only prints.
//
//	AZXMOD_MEASURE=50,200,7 go test ./pkg/engine/db -run TestMeasurePrune -v
func TestMeasurePrune(t *testing.T) {
	var models, ents, days int
	if _, err := fmt.Sscanf(os.Getenv("AZXMOD_MEASURE"), "%d,%d,%d", &models, &ents, &days); err != nil {
		t.Skip("AZXMOD_MEASURE not set")
	}
	ctx := context.Background()
	d, err := Open(ctx, Config{Engine: SQLite, SQLitePath: filepath.Join(t.TempDir(), "m.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := t0.Add(time.Duration(days) * 24 * time.Hour)
	var es []Entity
	var trs []Transition
	var pts []SignalPoint
	for m := 0; m < models; m++ {
		mid := fmt.Sprintf("m%03d", m)
		for e := 0; e < ents; e++ {
			eid := fmt.Sprintf("e%03d", e)
			es = append(es, Entity{Model: mid, ID: eid, DisplayName: eid, FirstSeen: t0, LastSeen: end})
			for h := 0; h < days*24; h += 2 {
				at := t0.Add(time.Duration(h) * time.Hour)
				trs = append(trs, Transition{mid, eid, at, Healthy, Degraded, ""})
				pts = append(pts, SignalPoint{mid, eid, "s", at, Healthy, nil, ""})
			}
		}
	}
	timeIt := func(name string, f func() error) {
		s := time.Now()
		if err := f(); err != nil {
			t.Fatal(err)
		}
		t.Logf("%-28s %v", name, time.Since(s).Round(time.Millisecond))
	}
	timeIt("SeenEntities (new)", func() error { return d.SeenEntities(ctx, es) })
	timeIt("SeenEntities (known)", func() error { return d.SeenEntities(ctx, es) })
	timeIt("record history", func() error {
		for i := 0; i < len(trs); i += 5000 {
			if err := d.RecordTransitions(ctx, trs[i:min(i+5000, len(trs))]); err != nil {
				return err
			}
			if err := d.RecordSignalPoints(ctx, pts[i:min(i+5000, len(pts))]); err != nil {
				return err
			}
		}
		return nil
	})
	t.Logf("rows: %d transitions, %d signal points", len(trs), len(pts))
	var n int64
	timeIt("Prune (keeps the last day)", func() error { var err error; n, err = d.Prune(ctx, end.Add(-24*time.Hour)); return err })
	t.Logf("pruned %d", n)
	timeIt("Prune again (nothing old)", func() error { _, err := d.Prune(ctx, end.Add(-24*time.Hour)); return err })
	// the models stop being seen: all go
	timeIt("Prune (all entities gone)", func() error { _, err := d.Prune(ctx, end.Add(48*time.Hour)); return err })
}
