package appdata

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// RecordedHistory reads the plugin's record of an entity's history from the app (GET history/entity, pkg/app,
// history.go), as the datasource's service account.
type RecordedHistory struct {
	HTTP    *http.Client
	Grafana Endpoint

	mu    sync.Mutex
	cache map[string]cachedRecorded
}

type cachedRecorded struct {
	at time.Time
	r  healthmodels.Recorded
}

// recordedTTL is how long an answer is reused: a page reads the same entity's history for several views, and every
// read is a round trip to the app and its database. The recorder looks once a minute, so 15 s loses nothing.
const recordedTTL = 15 * time.Second

var _ healthmodels.RecordedHistory = (*RecordedHistory)(nil)

func (r *RecordedHistory) RecordedEntityHistory(ctx context.Context, modelID, entityName string, from, to time.Time) (healthmodels.Recorded, error) {
	key := fmt.Sprintf("%s|%s|%d|%d", modelID, entityName, from.Truncate(time.Minute).Unix(), to.Truncate(time.Minute).Unix())
	r.mu.Lock()
	c, ok := r.cache[key]
	r.mu.Unlock()
	if ok && time.Since(c.at) < recordedTTL {
		return c.r, nil
	}
	rec, err := r.fetch(ctx, modelID, entityName, from, to)
	if err != nil {
		return healthmodels.Recorded{}, err
	}
	r.mu.Lock()
	if len(r.cache) > 2000 {
		clear(r.cache)
	}
	if r.cache == nil {
		r.cache = map[string]cachedRecorded{}
	}
	r.cache[key] = cachedRecorded{time.Now(), rec}
	r.mu.Unlock()
	return rec, nil
}

func (r *RecordedHistory) fetch(ctx context.Context, modelID, entityName string, from, to time.Time) (healthmodels.Recorded, error) {
	q := url.Values{"model": {modelID}, "entity": {entityName}, "from": {from.UTC().Format(time.RFC3339Nano)}, "to": {to.UTC().Format(time.RFC3339Nano)}}
	var reply struct {
		Start       string                    `json:"start"`
		Transitions []healthmodels.Transition `json:"transitions"`
		End         string                    `json:"end"`
		Covered     bool                      `json:"covered"`
		First       time.Time                 `json:"first"`
		Through     time.Time                 `json:"through"`
	}
	if err := (getJSON{HTTP: r.HTTP, Grafana: r.Grafana, Path: Resource("history/entity"), Query: q, Limit: 16 << 20}).get(ctx, &reply); err != nil {
		return healthmodels.Recorded{}, err
	}
	return healthmodels.Recorded{Start: reply.Start, Transitions: reply.Transitions, End: reply.End, OK: reply.Covered, First: reply.First, Through: reply.Through}, nil
}
