package maintenance

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	hmmaint "github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// graphTTL is how long a model's graph is reused for the windows' scope: several notifications, the watcher and the open
// cards read it within moments.
const graphTTL = 15 * time.Second

type graphCache struct {
	mu sync.Mutex
	m  map[string]cachedGraph
}

type cachedGraph struct {
	at    time.Time
	nodes []graph.GraphNode
	edges []graph.GraphEdge
}

// graphOf reads a model's graph (the injected reader in tests, else the datasource's through the service account),
// reused for graphTTL. Never under the notifier's lock: a slow datasource must not block it.
func (s *Windows) graphOf(ctx context.Context, modelID string) ([]graph.GraphNode, []graph.GraphEdge, error) {
	key := strings.ToLower(modelID)
	s.graphsSeen.mu.Lock()
	c, ok := s.graphsSeen.m[key]
	s.graphsSeen.mu.Unlock()
	if ok && time.Since(c.at) < graphTTL {
		return c.nodes, c.edges, nil
	}
	var read graph.GraphReader
	switch {
	case s.graphs != nil:
		read = s.graphs
	case s.grafana != nil:
		read = graph.ModelGraph(s.grafana)
	default:
		return nil, nil, fmt.Errorf("no way to read the model's graph")
	}
	nodes, edges, err := read(ctx, modelID)
	if err != nil {
		return nil, nil, err
	}
	s.graphsSeen.mu.Lock()
	if s.graphsSeen.m == nil {
		s.graphsSeen.m = map[string]cachedGraph{}
	}
	s.graphsSeen.m[key] = cachedGraph{time.Now(), nodes, edges}
	s.graphsSeen.mu.Unlock()
	return nodes, edges, nil
}

// activeFor are the active windows of the model.
func (s *Windows) activeFor(modelID string, now time.Time) []records.Window {
	var out []records.Window
	for _, w := range s.n.Records().AllWindows() {
		if _, ok := w.TargetOf(modelID); ok && w.Active(now) {
			out = append(out, w)
		}
	}
	slices.SortFunc(out, func(a, b records.Window) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// maxVia is how many entities a card names for an alert above a window.
const maxVia = 3

// holdOf is what holds the notification back among the active windows, nil when none does:
//   - a window that covers the alert's entity (the model, the entity, or an entity above it with everything below);
//     the one ending last;
//   - else, when the alert fails only because of what windows cover: the entity has no failing signals of its own,
//     and every Degraded or Unhealthy entity below it is covered, or has no failing signals of its own and fails only
//     because of covered ones (explained). The card names those entities.
//
// The model's graph is read (memoized, graphOf) only when windows of the model exist and none covers the entity
// without it. A graph that can't be read covers nothing below: the notification is posted.
func (s *Windows) holdOf(ctx context.Context, p card.Payload, now time.Time) *hold {
	a, _ := p.Lead()
	modelID, entity := a.Labels["model_id"], a.Labels["entity"]
	if modelID == "" || a.Labels["alertname"] == "DatasourceError" {
		return nil
	}
	wins := s.activeFor(modelID, now)
	if len(wins) == 0 {
		return nil
	}
	var best *records.Window
	later := func(w records.Window) {
		if best == nil || w.End.After(best.End) {
			best = &w
		}
	}
	for _, w := range wins {
		if w.Covers(modelID, entity, nil) {
			later(w)
		}
	}
	if best != nil {
		return &hold{w: *best, modelID: modelID, until: best.End}
	}
	nodes, graphEdges, err := s.graphOf(ctx, modelID)
	if err != nil {
		log.DefaultLogger.Warn("Reading a model's graph for its maintenance windows failed", "error", err)
		return nil
	}
	edges := make([]hmmaint.Edge, 0, len(graphEdges))
	for _, e := range graphEdges {
		edges = append(edges, hmmaint.Edge{Parent: e.Source, Child: e.Target})
	}
	for _, w := range wins {
		if w.Covers(modelID, entity, func() ([]hmmaint.Edge, error) { return edges, nil }) {
			later(w)
		}
	}
	if best != nil {
		return &hold{w: *best, modelID: modelID, until: best.End}
	}
	return s.explainedBy(modelID, entity, wins, nodes, edges)
}

func failing(state string) bool { return state == "Degraded" || state == "Unhealthy" }

// explainedBy decides the alert above a window: held when every failing entity below it is explained by the windows.
func (s *Windows) explainedBy(modelID, entity string, wins []records.Window, nodes []graph.GraphNode, edges []hmmaint.Edge) *hold {
	byID := map[string]graph.GraphNode{}
	var all []string
	for _, nd := range nodes {
		byID[nd.ID] = nd
		all = append(all, nd.ID)
	}
	if own, ok := byID[entity]; !ok || own.IssueState != "" {
		return nil // its own signals fail: that's not maintenance's to hide
	}
	children := map[string][]string{}
	for _, e := range edges {
		children[e.Parent] = append(children[e.Parent], e.Child)
	}
	// the window ending last among those covering an entity
	covering := map[string]records.Window{}
	for _, w := range wins {
		for id := range w.Entities(modelID, all, edges) {
			if cur, ok := covering[id]; !ok || w.End.After(cur.End) {
				covering[id] = w
			}
		}
	}
	type verdict struct {
		explained bool
		until     time.Time
		window    records.Window
		via       []string
	}
	memo := map[string]verdict{}
	var explain func(id string, visiting map[string]bool) verdict
	explain = func(id string, visiting map[string]bool) verdict {
		if v, ok := memo[id]; ok {
			return v
		}
		if w, ok := covering[id]; ok {
			v := verdict{true, w.End, w, []string{cmpTitle(byID[id])}}
			memo[id] = v
			return v
		}
		if visiting[id] || byID[id].IssueState != "" {
			return verdict{}
		}
		visiting[id] = true
		defer delete(visiting, id)
		v := verdict{explained: true}
		found := false
		for _, c := range children[id] {
			if !failing(byID[c].State) {
				continue
			}
			cv := explain(c, visiting)
			if !cv.explained {
				return verdict{}
			}
			// It holds until the first of the windows behind it ends
			if !found || cv.until.Before(v.until) {
				v.until, v.window = cv.until, cv.window
			}
			found = true
			for _, t := range cv.via {
				if !slices.Contains(v.via, t) {
					v.via = append(v.via, t)
				}
			}
		}
		if !found {
			return verdict{}
		}
		memo[id] = v
		return v
	}
	v := explain(entity, map[string]bool{})
	if !v.explained || len(v.via) == 0 {
		return nil
	}
	via := v.via
	if len(via) > maxVia {
		via = append(via[:maxVia:maxVia], fmt.Sprintf("%d more", len(v.via)-maxVia))
	}
	return &hold{w: v.window, modelID: modelID, via: via, until: v.until}
}

func cmpTitle(n graph.GraphNode) string {
	if n.Title != "" {
		return n.Title
	}
	return n.ID
}
