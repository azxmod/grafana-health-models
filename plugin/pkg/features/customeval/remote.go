package customeval

import (
	"context"
	"fmt"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/evaluator"
)

// Frames runs one of the datasource's queries on every datasource of the type as the app's service account, the
// frames of each in the route's order (dsroute.Router.QueryFramesAll).
type Frames func(ctx context.Context, query map[string]any) ([]frames.Frame, error)

// Remote reads the roots of the models that custom entities nest from other sources through the datasource's
// nestedRoot query: the datasource answers from the source's model list and snapshot (the app's poll), so nothing
// here calls the source.
type Remote struct{ Frames Frames }

var _ evaluator.Remote = Remote{}

// RootStates is the state of each nested model's root, by ID or by name.
func (r Remote) RootStates(ctx context.Context, refs []healthmodels.Nesting) map[healthmodels.Nesting]evaluator.RootRead {
	out := map[healthmodels.Nesting]evaluator.RootRead{}
	for _, n := range refs {
		out[n] = r.read(ctx, n)
	}
	return out
}

func (r Remote) read(ctx context.Context, n healthmodels.Nesting) evaluator.RootRead {
	label := n.Name
	q := map[string]any{"queryType": "nestedRoot", "source": n.Source, "modelName": n.Name}
	if n.ModelID != "" {
		label, q["modelId"] = n.ModelID, n.ModelID
	}
	if r.Frames == nil {
		return evaluator.RootRead{Err: "the app has no access to Grafana"}
	}
	fs, err := r.Frames(ctx, q)
	if err != nil {
		return evaluator.RootRead{Err: fmt.Sprintf("the health model %s can't be looked up in the source %s: %v", label, n.Source, err)}
	}
	return find(fs, label)
}

// find is the model in the nestedRoot frames: the datasources that list it give one row each, the same ID once.
// Different IDs under one name are ambiguous.
func find(fs []frames.Frame, label string) evaluator.RootRead {
	var hits []evaluator.RootRead
	seen := map[string]bool{}
	source := ""
	for _, f := range fs {
		if f.Name != "nestedRoot" {
			continue
		}
		for i := range f.Cols["id"] {
			id := f.Str("id", i)
			if id == "" || seen[strings.ToLower(id)] {
				continue
			}
			seen[strings.ToLower(id)] = true
			source = f.Str("Type", i)
			rr := evaluator.RootRead{ModelID: id, State: f.Str("State", i), Source: source}
			if msg := f.Str("Error", i); msg != "" || rr.State == "" {
				if msg == "" {
					msg = "it has no state"
				}
				rr.State, rr.Err = "", fmt.Sprintf("the health model %s (%s) can't be read: %s", label, source, msg)
			}
			hits = append(hits, rr)
		}
	}
	switch len(hits) {
	case 0:
		return evaluator.RootRead{Err: fmt.Sprintf("the health model %s isn't in the source (or the identity can't see it)", label)}
	case 1:
		return hits[0]
	}
	return evaluator.RootRead{Source: source, Err: fmt.Sprintf("more than one model of %s is named %s: name it by modelId", source, label)}
}
