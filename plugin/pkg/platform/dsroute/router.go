package dsroute

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

const (
	// routesTTL is how long the routes are used before the model lists are read again.
	routesTTL = time.Minute
	// refreshTimeout bounds one read of every datasource's model list; it runs under a context of its own, not the
	// caller's, which may end first.
	refreshTimeout = 45 * time.Second
	// keepMissing is how many reads in a row a datasource may be missing from Grafana's list, or list no model, before its
	// models are dropped.
	keepMissing = 3
)

// Datasource is a datasource of the AzX Health Models type.
type Datasource struct{ UID, Name string }

// Problem is a datasource that makes the union of the model lists partial.
type Problem struct {
	Datasource Datasource
	// Reason is what is wrong, as a phrase: "can't be queried: ...", "says its model list is partial", "lists no model".
	Reason string
}

// Router is the route of every model to its datasource, and the union of the datasources' model lists. Create it with
// New; it is safe for concurrent use.
type Router struct {
	c *grafana.Client
	// Seed is the models a datasource listed before the process started (the poll's stored list; nil: none), for the
	// first read when the datasource can't answer: a restart doesn't move its models to another datasource.
	Seed func(ctx context.Context, uid string) []string

	mu       sync.Mutex
	at       time.Time
	flight   chan struct{} // closed when the read in progress ends
	lists    map[string][]string
	missing  map[string]int
	empties  map[string]int // reads in a row a datasource listed no model
	routes   Routes
	problems []Problem
}

// New is the router over the app's Grafana client, which it also tells to send a query about a model to its owner.
func New(c *grafana.Client) *Router {
	r := &Router{c: c, lists: map[string][]string{}, missing: map[string]int{}, empties: map[string]int{}}
	c.UseRouter(r)
	return r
}

// Datasources are the datasources of the type, in Order.
func (r *Router) Datasources(ctx context.Context) ([]Datasource, error) {
	var list []struct {
		UID  string `json:"uid"`
		Name string `json:"name"`
		Type string `json:"type"`
	}
	if err := r.c.Do(ctx, http.MethodGet, "/api/datasources", nil, &list); err != nil {
		return nil, errors.New("can't list the datasources: " + err.Error())
	}
	var out []Datasource
	for _, d := range list {
		if d.Type == ids.DatasourceType {
			out = append(out, Datasource{d.UID, d.Name})
		}
	}
	slices.SortFunc(out, func(a, b Datasource) int { return orderOf(a.UID, b.UID) })
	return out, nil
}

// Route is the UID of the datasource that owns the model: the one the app reads, alerts, resolves, draws and
// acknowledges it through. The provisioned datasource when no datasource lists it. The routes are read at most once a
// minute, in the background; only the very first call waits for them.
func (r *Router) Route(ctx context.Context, modelID string) string {
	r.ensure(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	if uid, ok := r.routes.Owner(modelID); ok {
		return uid
	}
	return ids.DatasourceUID
}

// Problems are the datasources that made the last read of the model lists partial (nothing is pruned meanwhile).
func (r *Router) Problems(ctx context.Context) []Problem {
	r.ensure(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.problems)
}

// ensure starts a read of the model lists when the last one is old (one at a time) and waits for it only when there
// is none yet.
func (r *Router) ensure(ctx context.Context) {
	r.mu.Lock()
	first := r.at.IsZero()
	if !first && time.Since(r.at) < routesTTL {
		r.mu.Unlock()
		return
	}
	if r.flight == nil {
		r.flight = make(chan struct{})
		go r.refresh(r.flight)
	}
	wait := r.flight
	r.mu.Unlock()
	if first {
		select {
		case <-wait:
		case <-ctx.Done():
		}
	}
}

// refresh reads every datasource's model list and draws the routes from them. A datasource keeps the models it listed
// before when it fails or says its list is partial (a blip doesn't move a model), and when Grafana's list misses it
// for a read or two.
func (r *Router) refresh(done chan struct{}) {
	ctx, cancel := context.WithTimeout(context.Background(), refreshTimeout)
	defer cancel()
	defer close(done)
	ds, err := r.Datasources(ctx)
	r.mu.Lock()
	old, oldEmpties := r.lists, r.empties
	r.mu.Unlock()
	lists, problems, missing, empties := map[string][]string{}, []Problem(nil), map[string]int{}, map[string]int{}
	if err != nil {
		// Not again for a while: the callers use the routes there are
		r.mu.Lock()
		r.at, r.flight = time.Now(), nil
		r.mu.Unlock()
		return
	}
	uids := make([]string, len(ds))
	for i, d := range ds {
		uids[i] = d.UID
	}
	results := r.read(ctx, uids, map[string]any{"queryType": "modelList"})
	for _, d := range ds {
		res := results[d.UID]
		base := old[d.UID]
		if base == nil && r.Seed != nil {
			base = r.Seed(ctx, d.UID)
		}
		list := ReadModelList(res.frames)
		got := list.IDs()
		switch {
		case res.err != nil:
			problems = append(problems, Problem{d, "can't be queried: " + res.err.Error()})
			lists[d.UID] = base
		case list.Partial:
			problems = append(problems, Problem{d, "says its model list is partial"})
			lists[d.UID] = union(base, got)
		case len(got) == 0:
			// An answer with no model is what a lost permission gives, and a blip too: it keeps the models for a few reads
			// like a failure does, and only a datasource that stays empty gives them up
			problems = append(problems, Problem{d, "lists no model"})
			if empties[d.UID] = oldEmpties[d.UID] + 1; empties[d.UID] < keepMissing {
				lists[d.UID] = base
			} else {
				lists[d.UID] = nil
			}
		default:
			lists[d.UID] = got
		}
	}
	r.mu.Lock()
	for uid, l := range old {
		if _, ok := lists[uid]; !ok && r.missing[uid]+1 < keepMissing {
			lists[uid], missing[uid] = l, r.missing[uid]+1
		}
	}
	r.lists, r.missing, r.empties, r.routes, r.problems = lists, missing, empties, NewRoutes(lists), problems
	r.at, r.flight = time.Now(), nil
	r.mu.Unlock()
}

// listResult is one datasource's answer to a model list query.
type listResult struct {
	frames []frames.Frame
	err    error
}

// read asks every datasource at once.
func (r *Router) read(ctx context.Context, uids []string, query map[string]any) map[string]listResult {
	out := map[string]listResult{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, uid := range uids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fs, err := r.c.QueryFramesOn(ctx, uid, query, "now-1h", "now")
			mu.Lock()
			out[uid] = listResult{fs, err}
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out
}

// union is the IDs of both, a model once (without regard to case).
func union(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, id := range slices.Concat(a, b) {
		if k := strings.ToLower(id); !seen[k] {
			seen[k] = true
			out = append(out, id)
		}
	}
	return out
}
