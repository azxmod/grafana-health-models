package azurehm

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// alertTTL is how long a read of the alerts is reused. The alerts stay live (they are Azure's, not part of the poll),
// but every page load asks for them several times (the models' active alerts, a model's alerts and its commitments'),
// each a Resource Graph query: a few seconds of reuse, with concurrent reads sharing one, keeps the number of viewers
// from setting the number of queries. Acknowledging clears it.
const alertTTL = 15 * time.Second

const alertCacheMax = 500

// alertCache holds the alerts read by (model, entity, range with its ends rounded down to the minute) or since a time.
type alertCache struct {
	mu      sync.Mutex
	entries map[string]alertEntry
	flight  singleflight.Group
	// good is the last read that worked for each scope (what was asked without its time range), kept apart from the
	// entries: the entries are by the minute of the range and are wiped when many, the last good read is for the
	// page that can't read now
	good map[string]goodRead
	// stales says of an entry that its list is an older read (markStale)
	stales map[string]healthmodels.StaleRead
}

// goodRead is the alerts of a scope as last read, from when on they were asked for and when they were read.
type goodRead struct {
	alerts []healthmodels.Alert
	from   time.Time
	at     time.Time
}

const goodReadsMax = 2000

// remember keeps a read that worked.
func (c *alertCache) remember(scope string, from time.Time, list []healthmodels.Alert, at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.good == nil {
		c.good = map[string]goodRead{}
	}
	// what is too old to show is dropped on every write, so the store stays as many as the scopes asked in five minutes
	for k, g := range c.good {
		if at.Sub(g.at) > staleAlertsFor {
			delete(c.good, k)
		}
	}
	if len(c.good) >= goodReadsMax {
		c.good = map[string]goodRead{}
	}
	c.good[scope] = goodRead{slices.Clone(list), from, at}
}

// recall is the scope's last good read, filtered to what is asked (keep), when it is at most staleAlertsFor old and
// reached back as far as asked.
func (c *alertCache) recall(scope string, from, now time.Time, keep func(healthmodels.Alert) bool) ([]healthmodels.Alert, time.Duration, bool) {
	c.mu.Lock()
	g, ok := c.good[scope]
	c.mu.Unlock()
	if !ok || now.Sub(g.at) > staleAlertsFor || g.from.After(from) {
		return nil, 0, false
	}
	out := []healthmodels.Alert{}
	for _, a := range g.alerts {
		if keep(a) {
			out = append(out, a)
		}
	}
	return out, now.Sub(g.at), true
}

// forgetGood drops the last good reads that could show an alert's old state: the all-models scope and the model's.
func (c *alertCache) forgetGood(modelID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.good {
		if k == scopeFired || strings.HasPrefix(k, scopeOfModel(modelID, "")) {
			delete(c.good, k)
		}
	}
}

const scopeFired = "fired"

// markStale says the read of key was answered with an older one; it lasts as long as the entry.
func (c *alertCache) markStale(key string, s healthmodels.StaleRead) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stales == nil {
		c.stales = map[string]healthmodels.StaleRead{}
	}
	c.stales[key] = s
}

// clearStale forgets the mark of key: it is read again.
func (c *alertCache) clearStale(key string) {
	c.mu.Lock()
	delete(c.stales, key)
	c.mu.Unlock()
}

// staleOf is what markStale said of the entry of key.
func (c *alertCache) staleOf(key string) (healthmodels.StaleRead, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.stales[key]
	return s, ok
}

// scopeOfModel is the scope of a model's alerts of an entity ("": the model's).
func scopeOfModel(modelID, entity string) string {
	return "model\x00" + strings.ToLower(modelID) + "\x00" + entity
}

type alertEntry struct {
	alerts  []healthmodels.Alert
	err     error // a failed read is kept as long, so a source that can't be reached is asked once, not per query
	expires time.Time
}

// staleAlertsFor is how old the last alerts read may be for a page to show them when Azure can't be asked (a timeout, a
// throttle, an Azure that is down): the alerts of a few minutes ago, not an error.
const staleAlertsFor = 5 * time.Minute

// staleOK says whether a failed read may be answered with the last good one: Azure didn't answer or answered
// "later", not "no" (a 403 is the identity's, and says so).
func staleOK(err error) bool {
	var armErr *azure.Error
	if errors.As(err, &armErr) {
		return armErr.Status == http.StatusTooManyRequests || armErr.Status >= 500
	}
	return azure.IsRemote(err)
}

// callerLimited says whether err is what a caller's own time made (its deadline, its leaving, the gate's answer to a
// wait longer than the caller had): it says nothing of Azure, and is never kept as the answer for the next caller.
func callerLimited(err error) bool {
	var armErr *azure.Error
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		(errors.As(err, &armErr) && armErr.Code == azure.ThrottledByQuota)
}

// read answers from the cache, else from load (one call at a time per key). Expired entries are dropped on every write, so
// the cache holds what the last alertTTL asked for.
func (c *alertCache) read(key string, now time.Time, load func() ([]healthmodels.Alert, error)) ([]healthmodels.Alert, error) {
	c.mu.Lock()
	e, ok := c.entries[key]
	c.mu.Unlock()
	if ok && now.Before(e.expires) {
		return slices.Clone(e.alerts), e.err
	}
	v, err, _ := c.flight.Do(key, func() (any, error) {
		list, err := load()
		if callerLimited(err) {
			return nil, err // the viewer left or ran out of time; the next one asks again
		}
		c.mu.Lock()
		for k, old := range c.entries {
			if !now.Before(old.expires) {
				delete(c.entries, k)
				delete(c.stales, k)
			}
		}
		if c.entries == nil || len(c.entries) >= alertCacheMax {
			c.entries, c.stales = map[string]alertEntry{}, nil
		}
		c.entries[key] = alertEntry{list, err, now.Add(alertTTL)}
		c.mu.Unlock()
		return list, err
	})
	if err != nil {
		return nil, err
	}
	return slices.Clone(v.([]healthmodels.Alert)), nil
}

func (c *alertCache) clear() {
	c.mu.Lock()
	c.entries, c.stales = nil, nil
	c.mu.Unlock()
}
