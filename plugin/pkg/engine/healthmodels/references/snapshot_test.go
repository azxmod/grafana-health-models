package references

import (
	"context"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// snapSrc is a polled source with a snapshot reader that counts its reads: a build reads the snapshots (never the
// source itself: Entities counts live reads), and a hit of the cache reads no snapshot at all.
type snapSrc struct {
	*fake
	snapshots, lives, lists *int
	stored                  map[string]bool
	stamp                   *string
}

func (s snapSrc) Models(ctx context.Context) ([]healthmodels.Model, error) {
	*s.lists++
	return s.fake.Models(ctx)
}

func (s snapSrc) Entities(ctx context.Context, id string) ([]healthmodels.Entity, error) {
	*s.lives++
	return s.fake.Entities(ctx, id)
}

func (s snapSrc) SnapshotEntities(ctx context.Context, id string) ([]healthmodels.Entity, time.Time, bool) {
	*s.snapshots++
	if !s.stored[id] {
		return nil, time.Time{}, false
	}
	e, _ := s.fake.Entities(ctx, id)
	return e, time.Unix(1, 0), true
}

func (s snapSrc) Stamp(context.Context) string                           { return *s.stamp }
func (snapSrc) PollModels(context.Context) ([]healthmodels.Model, error) { return nil, nil }
func (snapSrc) PollModel(context.Context, string) (healthmodels.ModelSnapshot, error) {
	return healthmodels.ModelSnapshot{}, nil
}
func (s snapSrc) ReadAt(_ context.Context, id string) (time.Time, bool) {
	return time.Unix(1, 0), s.stored[id]
}

func newSnapSrc(stored ...string) (snapSrc, *int, *int, *int) {
	var snapshots, lives, lists int
	st := map[string]bool{}
	for _, id := range stored {
		st[id] = true
	}
	stamp := "1"
	return snapSrc{shop(map[string]string{"c/a/ax": "c/lib"}, "a", "lib"), &snapshots, &lives, &lists, st, &stamp}, &snapshots, &lives, &lists
}

// A build reads the snapshots only: a model the poll hasn't stored is unknown, and is not read from the source itself.
func TestBuildNeverReadsTheSourceLive(t *testing.T) {
	src, snaps, lives, _ := newSnapSrc("c/a")
	x := Build(context.Background(), healthmodels.Sources{src})
	if *lives != 0 || *snaps != 2 {
		t.Errorf("%d live reads, %d snapshot reads; want 0 and 2", *lives, *snaps)
	}
	if x.Complete() || x.Count("c/lib") != 1 {
		t.Errorf("complete %v, lib nested in %d", x.Complete(), x.Count("c/lib"))
	}
}

// A hit of the cache lists nothing and reads no snapshot, whatever the models' snapshots hold; a new stamp builds again;
// a caller's own listing is used for the build, so the query lists exactly once; an index that isn't complete is kept
// under its key too, so a model the poll never reads costs one build per stamp, not one per query.
func TestCacheHitReadsNoSnapshot(t *testing.T) {
	src, snaps, lives, lists := newSnapSrc("c/a", "c/lib")
	c := &Cache{}
	ctx := context.Background()
	srcs := healthmodels.Sources{src}
	first := c.Get(ctx, srcs, nil)
	if !first.Complete() || *snaps != 2 || *lists != 1 {
		t.Fatalf("first: complete %v, %d snapshot reads, %d lists", first.Complete(), *snaps, *lists)
	}
	for i := 0; i < 3; i++ {
		if c.Get(ctx, srcs, nil) != first {
			t.Fatal("a hit returns the kept index")
		}
	}
	if *snaps != 2 || *lists != 1 || *lives != 0 {
		t.Errorf("after 3 hits: %d snapshot reads (want 2), %d lists (want 1), %d live reads", *snaps, *lists, *lives)
	}
	// The caller listed: the build uses its list, and nothing is listed again
	*src.stamp = "2"
	l := Listed{Models: []healthmodels.Model{{ID: "c/a", Name: "a"}, {ID: "c/lib", Name: "lib"}}}
	if c.Get(ctx, srcs, &l) == first || *snaps != 4 || *lists != 1 {
		t.Errorf("a new stamp builds again from the caller's list: %d snapshot reads, %d lists", *snaps, *lists)
	}
}

// A model the poll can never read: the incomplete index is built once per stamp, not once per query.
func TestAnIncompleteIndexIsKeptPerStamp(t *testing.T) {
	src, snaps, _, _ := newSnapSrc("c/a")
	c := &Cache{}
	ctx := context.Background()
	srcs := healthmodels.Sources{src}
	a := c.Get(ctx, srcs, nil)
	for i := 0; i < 5; i++ {
		if c.Get(ctx, srcs, nil) != a {
			t.Fatal("the incomplete index is kept")
		}
	}
	if a.Complete() || *snaps != 2 {
		t.Errorf("complete %v, %d snapshot reads; want one build (2 reads) for six queries", a.Complete(), *snaps)
	}
	*src.stamp = "2"
	if c.Get(ctx, srcs, nil) == a || *snaps != 4 {
		t.Errorf("a new stamp builds it again: %d snapshot reads", *snaps)
	}
	src.stored["c/lib"] = true
	*src.stamp = "3"
	if !c.Get(ctx, srcs, nil).Complete() {
		t.Error("complete once the poll stored the model and the stamp moved")
	}
}

// With no models snapshot the source's stamp is empty: the cache goes by the clock (a hit within ten seconds), and
// still lists nothing on a hit.
func TestEmptyStampGoesByTheClock(t *testing.T) {
	src, _, _, lists := newSnapSrc("c/a", "c/lib")
	*src.stamp = ""
	c := &Cache{}
	ctx := context.Background()
	srcs := healthmodels.Sources{src}
	first := c.Get(ctx, srcs, nil)
	if c.Get(ctx, srcs, nil) != first || *lists != 1 {
		t.Errorf("a hit within the bucket: %d lists", *lists)
	}
}
