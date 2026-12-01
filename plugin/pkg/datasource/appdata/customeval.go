package appdata

import (
	"context"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
)

// statesTTL is how long a model's evaluated states are reused: a query reads the entities many times.
const statesTTL = 5 * time.Second

// CustomEvaluations reads the custom models' evaluated states and history from the evaluator in the app (its
// resources, pkg/app, custom.go), as the datasource's service account.
type CustomEvaluations struct {
	HTTP    *http.Client
	Grafana Endpoint

	mu     sync.Mutex
	states map[string]cachedStates
}

type cachedStates struct {
	at time.Time
	st map[string]custom.EntityStatus
}

var _ custom.Evaluations = (*CustomEvaluations)(nil)

func (n *CustomEvaluations) get(ctx context.Context, path string, q url.Values, out any) error {
	return getJSON{HTTP: n.HTTP, Grafana: n.Grafana, Path: Resource("custom/" + path), Query: q, Limit: 8 << 20,
		Status: func(code int) (bool, error) { return code == http.StatusConflict, custom.ErrNotReady }}.get(ctx, out)
}

func (n *CustomEvaluations) States(ctx context.Context, model string) (map[string]custom.EntityStatus, error) {
	n.mu.Lock()
	c, ok := n.states[model]
	n.mu.Unlock()
	if ok && time.Since(c.at) < statesTTL {
		return c.st, nil
	}
	var st map[string]custom.EntityStatus
	if err := n.get(ctx, "states", url.Values{"model": {model}}, &st); err != nil {
		return nil, err
	}
	n.mu.Lock()
	if n.states == nil {
		n.states = map[string]cachedStates{}
	}
	n.states[model] = cachedStates{time.Now(), st}
	n.mu.Unlock()
	return st, nil
}

func historyQuery(model, entity, signal string, from, to time.Time) url.Values {
	q := url.Values{"model": {model}, "entity": {entity}, "from": {from.UTC().Format(time.RFC3339Nano)}, "to": {to.UTC().Format(time.RFC3339Nano)}}
	if signal != "" {
		q.Set("signal", signal)
	}
	return q
}

func (n *CustomEvaluations) EntityHistory(ctx context.Context, model, entity string, from, to time.Time) (string, []healthmodels.Transition, string, error) {
	var r custom.EntityHistoryReply
	if err := n.get(ctx, "history", historyQuery(model, entity, "", from, to), &r); err != nil {
		return "", nil, "", err
	}
	return r.Start, r.Transitions, r.End, nil
}

var _ custom.AnnotationReader = (*CustomEvaluations)(nil)

func (n *CustomEvaluations) GrafanaAnnotations(ctx context.Context, model, entity string, from, to time.Time) ([]custom.GrafanaAnnotation, error) {
	q := historyQuery(model, entity, "", from, to)
	if entity == "" {
		q.Del("entity")
	}
	var list []custom.GrafanaAnnotation
	err := n.get(ctx, "annotations", q, &list)
	return list, err
}

func (n *CustomEvaluations) SignalHistory(ctx context.Context, model, entity, signal string, from, to time.Time) ([]healthmodels.SignalPoint, error) {
	var r custom.SignalHistoryReply
	if err := n.get(ctx, "history", historyQuery(model, entity, signal, from, to), &r); err != nil {
		return nil, err
	}
	return r.Points, nil
}
