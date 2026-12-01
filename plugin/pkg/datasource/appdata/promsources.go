package appdata

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

const (
	// promSourcesTTL is how long the list of Prometheus datasources is reused; promSourcesFailedTTL how long a
	// failed read is remembered, so queries don't each wait for an app that is down.
	promSourcesTTL       = time.Minute
	promSourcesFailedTTL = 30 * time.Second
)

// PrometheusSources reads Grafana's Prometheus datasources through the app's resource (GET prometheus-datasources,
// pkg/features/promsources), as the datasource's service account.
type PrometheusSources struct {
	HTTP    *http.Client
	Grafana Endpoint

	flight singleflight.Group
	mu     sync.Mutex
	at     time.Time
	last   []healthmodels.QueryDatasource
	err    error
}

var _ healthmodels.PrometheusDatasources = (*PrometheusSources)(nil)

// PrometheusDatasources is the list, reused for a minute (a failure for 30 s). Concurrent readers share one call.
func (p *PrometheusSources) PrometheusDatasources(ctx context.Context) ([]healthmodels.QueryDatasource, error) {
	if list, err, ok := p.cached(); ok {
		return list, err
	}
	v, err, _ := p.flight.Do("list", func() (any, error) {
		if list, err, ok := p.cached(); ok {
			return list, err
		}
		list, err := p.fetch(ctx)
		// A caller giving up says nothing about the app
		if err == nil || !errors.Is(err, context.Canceled) {
			p.mu.Lock()
			p.at, p.last, p.err = time.Now(), list, err
			p.mu.Unlock()
		}
		return list, err
	})
	list, _ := v.([]healthmodels.QueryDatasource)
	return list, err
}

func (p *PrometheusSources) cached() ([]healthmodels.QueryDatasource, error, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	ttl := promSourcesTTL
	if p.err != nil {
		ttl = promSourcesFailedTTL
	}
	if p.at.IsZero() || time.Since(p.at) >= ttl {
		return nil, nil, false
	}
	return p.last, p.err, true
}

func (p *PrometheusSources) fetch(ctx context.Context) ([]healthmodels.QueryDatasource, error) {
	var out struct {
		Datasources []healthmodels.QueryDatasource `json:"datasources"`
	}
	err := getJSON{HTTP: p.HTTP, Grafana: p.Grafana, Path: Resource("prometheus-datasources"), Limit: 4 << 20,
		Prefix: "reading the Prometheus datasources: "}.get(ctx, &out)
	if err != nil {
		return nil, err
	}
	return out.Datasources, nil
}
