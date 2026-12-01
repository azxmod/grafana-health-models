package azurehm

import (
	"context"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// A fresh read (an alert card's image) doesn't take the poll's states, which are up to a minute old when an alert
// fires: it reaches Azure, for the entities and the relationships.
func TestFreshReadBypassesTheSnapshot(t *testing.T) {
	now := time.Date(2026, 11, 21, 9, 0, 30, 0, time.UTC)
	svc, snaps, calls := snapshotFixture(t, now)
	healthy := snapshotOfShop()
	healthy.Entities[0].Properties.HealthState = "Healthy"
	snaps.put(t, healthmodels.SnapshotModel, snapModel, healthy, now.Add(-50*time.Second))
	ctx := context.Background()

	es, err := svc.Entities(ctx, snapModel)
	if err != nil || es[0].Properties.HealthState != "Healthy" || calls.Load() != 0 {
		t.Fatalf("an ordinary read: %+v, %v, %d calls; want the snapshot's state and no call", es, err, calls.Load())
	}
	fresh := healthmodels.AsFresh(ctx)
	if _, err := svc.Entities(fresh, snapModel); err == nil || calls.Load() == 0 {
		t.Fatalf("a fresh read: err %v, %d calls; want Azure asked (the stub fails it)", err, calls.Load())
	}
	before := calls.Load()
	if _, err := svc.Relationships(fresh, snapModel); err == nil || calls.Load() == before {
		t.Fatalf("fresh relationships: err %v; want Azure asked", err)
	}
}
