package appdata

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// routesTTL is how long the models a datasource owns are reused (the app draws its routes once a minute); a failed
// read is remembered a moment, so queries don't each wait for an app that is down.
const (
	routesTTL       = 10 * time.Second
	routesFailedTTL = 5 * time.Second
)

// Routes reads which models this datasource owns (GET routes, pkg/platform/dsroute): the app's route of each model to
// the one datasource that reads, alerts and resolves it.
type Routes struct {
	HTTP    *http.Client
	Grafana Endpoint
	// Datasource is the UID of the datasource that asks
	Datasource string

	mu  sync.Mutex
	at  time.Time
	set map[string]bool
	err error
}

// Owns says whether the model is the datasource's (without regard to case). An error when the app can't say: a
// reader that leaves models out by it must not guess.
func (r *Routes) Owns(ctx context.Context) (func(modelID string) bool, error) {
	r.mu.Lock()
	ttl := routesTTL
	if r.err != nil {
		ttl = routesFailedTTL
	}
	if !r.at.IsZero() && time.Since(r.at) < ttl {
		set, err := r.set, r.err
		r.mu.Unlock()
		return owns(set), err
	}
	r.mu.Unlock()
	set, err := r.fetch(ctx)
	r.mu.Lock()
	r.at, r.set, r.err = time.Now(), set, err
	r.mu.Unlock()
	return owns(set), err
}

func owns(set map[string]bool) func(string) bool {
	return func(id string) bool { return set[strings.ToLower(strings.TrimSpace(id))] }
}

func (r *Routes) fetch(ctx context.Context) (map[string]bool, error) {
	var reply struct {
		Models []string `json:"models"`
	}
	err := getJSON{HTTP: r.HTTP, Grafana: r.Grafana, Path: Resource("routes"), Query: url.Values{"datasource": {r.Datasource}}, Limit: 8 << 20,
		Prefix: "reading which models the datasource owns: "}.get(ctx, &reply)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, id := range reply.Models {
		set[strings.ToLower(id)] = true
	}
	return set, nil
}
