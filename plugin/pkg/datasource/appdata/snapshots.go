package appdata

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Snapshots reads what the polls stored in the app's database (GET snapshot, pkg/features/recorder, snapshots.go), as
// the datasource's service account.
type Snapshots struct {
	HTTP    *http.Client
	Grafana Endpoint
	// Datasource is the UID of the datasource that reads: the model list it is shown is the one stored under its UID
	Datasource string

	mu    sync.Mutex
	cache map[string]cachedSnapshot
}

type cachedSnapshot struct {
	at    time.Time
	s     healthmodels.StoredSnapshot
	found bool
	err   error
}

// fresh is whether the entry can still be used: snapshotTTL for an answer, snapshotFailedTTL for a failure.
func (c cachedSnapshot) fresh() bool {
	if c.err != nil {
		return time.Since(c.at) < snapshotFailedTTL
	}
	return time.Since(c.at) < snapshotTTL
}

// snapshotTTL is how long an answer (a missing snapshot too) is reused: a dashboard asks for the same model's
// entities, relationships and states in a dozen queries, each a round trip to the app and its database. The poll
// looks once a minute, so a few seconds lose nothing.
const snapshotTTL = 5 * time.Second

// snapshotFailedTTL is how long a failed read is remembered, so queries don't each wait for the app while it is down
// (the source asks Azure meanwhile).
const snapshotFailedTTL = 30 * time.Second

var _ healthmodels.Snapshots = (*Snapshots)(nil)

func (r *Snapshots) Snapshot(ctx context.Context, kind, modelID string) (healthmodels.StoredSnapshot, bool, error) {
	if kind == healthmodels.SnapshotModels {
		modelID = r.Datasource
	}
	key := kind + "\x00" + modelID
	r.mu.Lock()
	c, ok := r.cache[key]
	r.mu.Unlock()
	if ok && c.fresh() {
		return c.s, c.found, c.err
	}
	s, found, err := r.fetch(ctx, kind, modelID)
	r.mu.Lock()
	if len(r.cache) > 500 {
		clear(r.cache)
	}
	if r.cache == nil {
		r.cache = map[string]cachedSnapshot{}
	}
	if err == nil || !errors.Is(err, context.Canceled) {
		r.cache[key] = cachedSnapshot{time.Now(), s, found, err}
	}
	r.mu.Unlock()
	return s, found, err
}

func (r *Snapshots) fetch(ctx context.Context, kind, modelID string) (healthmodels.StoredSnapshot, bool, error) {
	var reply struct {
		Body   json.RawMessage `json:"body"`
		ReadAt time.Time       `json:"readAt"`
	}
	found := true
	err := getJSON{HTTP: r.HTTP, Grafana: r.Grafana, Path: Resource("snapshot"), Query: url.Values{"kind": {kind}, "model": {modelID}}, Limit: 64 << 20,
		Status: func(code int) (bool, error) { found = code != http.StatusNotFound; return !found, nil }}.get(ctx, &reply)
	if err != nil || !found {
		return healthmodels.StoredSnapshot{}, false, err
	}
	return healthmodels.StoredSnapshot{Body: reply.Body, ReadAt: reply.ReadAt}, true, nil
}
