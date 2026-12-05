package references

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// unstampedFor is how long an index is kept when a source can't say when it changed (not a healthmodels.Stamper, or its
// stamp is empty).
const unstampedFor = 10 * time.Second

// Listed is what a caller already has of the sources' models: Sources.List's models and listings. A handler that listed
// them passes them on, so the index is not built from a second listing.
type Listed struct {
	Models   []healthmodels.Model
	Listings []healthmodels.Listing
}

// Cache keeps the index of one datasource's sources and builds it again when a stamped source's stamp changed (the
// Azure source's changes with each poll round, the custom source's with its files) or, for a source without a stamp,
// every ten seconds. A nil Cache builds every time.
type Cache struct {
	mu  sync.Mutex
	key string
	idx *Index
}

// Get is the index for the sources. The key is the sources' stamps alone, so a hit lists nothing and reads no snapshot
// but each stamp's (the Azure source's is one read of the models' snapshot). On a miss the index is built from `known`
// (the caller's own listing of all the sources), else from a listing of its own. An index that isn't complete is kept
// under its key too: a model the poll can never read doesn't make every query build it again, only each new stamp does.
func (c *Cache) Get(ctx context.Context, srcs healthmodels.Sources, known *Listed) *Index {
	if c == nil {
		return build(ctx, srcs, known)
	}
	key := fingerprint(ctx, srcs, time.Now())
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.idx == nil || c.key != key {
		c.idx, c.key = build(ctx, srcs, known), key
	}
	return c.idx
}

func build(ctx context.Context, srcs healthmodels.Sources, known *Listed) *Index {
	if known != nil {
		return BuildFrom(ctx, srcs, *known)
	}
	return Build(ctx, srcs)
}

// fingerprint changes when what BuildFrom reads changes: each stamped source's stamp, and for any other source a ten
// second bucket.
func fingerprint(ctx context.Context, srcs healthmodels.Sources, now time.Time) string {
	var b strings.Builder
	bucket := false
	for _, src := range srcs {
		s, ok := src.(healthmodels.Stamper)
		if stamp := ""; ok {
			if stamp = s.Stamp(ctx); stamp != "" {
				fmt.Fprintf(&b, "%s|", stamp)
				continue
			}
		}
		bucket = true
	}
	if bucket {
		fmt.Fprintf(&b, "t%d", now.UnixNano()/int64(unstampedFor))
	}
	return b.String()
}
