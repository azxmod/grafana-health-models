package appdata

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"
)

// MaintenanceReader reads the windows from the app.
type MaintenanceReader struct {
	HTTP    *http.Client
	Grafana Endpoint

	mu    sync.Mutex
	cache map[string]cachedWindows
}

type cachedWindows struct {
	at   time.Time
	list []maintenance.Window
	err  error
}

// fresh is whether the entry can still be used: windowsTTL for an answer, windowsFailedTTL for a failure.
func (c cachedWindows) fresh() bool {
	if c.err != nil {
		return time.Since(c.at) < windowsFailedTTL
	}
	return time.Since(c.at) < windowsTTL
}

// Windows are the model's windows (modelID "": every model's), upcoming, active and past.
func (r *MaintenanceReader) Windows(ctx context.Context, modelID string) ([]maintenance.Window, error) {
	if r == nil {
		return nil, nil
	}
	key := strings.ToLower(modelID)
	r.mu.Lock()
	c, ok := r.cache[key]
	r.mu.Unlock()
	if ok && c.fresh() {
		return c.list, c.err
	}
	list, err := r.fetch(ctx, modelID)
	r.mu.Lock()
	if r.cache == nil {
		r.cache = map[string]cachedWindows{}
	}
	r.cache[key] = cachedWindows{time.Now(), list, err}
	r.mu.Unlock()
	return list, err
}

// fetch asks the app for the windows.
func (r *MaintenanceReader) fetch(ctx context.Context, modelID string) ([]maintenance.Window, error) {
	q := url.Values{}
	if modelID != "" {
		q.Set("model_id", modelID)
	}
	var out struct {
		Windows []maintenance.Window `json:"windows"`
	}
	if err := (getJSON{HTTP: r.HTTP, Grafana: r.Grafana, Path: Resource("maintenance"), Query: q, Limit: 8 << 20}).get(ctx, &out); err != nil {
		return nil, err
	}
	return out.Windows, nil
}

// windowsTTL is how long a model's windows are reused: a query reads them many times.
const windowsTTL = 10 * time.Second

// windowsFailedTTL is how long a failed read is remembered, so queries don't each wait for the app while it is down.
const windowsFailedTTL = 30 * time.Second
