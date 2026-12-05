package dsroute

import (
	"context"
	"errors"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
)

// Lister reads the union of the datasources' model lists (*Router).
type Lister interface {
	ModelLists(ctx context.Context, query map[string]any) ([]frames.Frame, error)
}

// QueryFramesAll is the query on every datasource of the type, the frames of each in Order (the first datasource that
// has a model is its owner, so a reader that keeps the first row of a model keeps the owner's). A datasource that fails
// is left out; an error when every one does.
func (r *Router) QueryFramesAll(ctx context.Context, query map[string]any) ([]frames.Frame, error) {
	ds, err := r.Datasources(ctx)
	if err != nil {
		return nil, err
	}
	if len(ds) == 0 {
		return nil, errors.New("no AzX Health Models datasource")
	}
	results := r.read(ctx, uids(ds), query)
	var out []frames.Frame
	var firstErr error
	answered := 0
	for _, d := range ds {
		if res := results[d.UID]; res.err != nil {
			if firstErr == nil {
				firstErr = res.err
			}
		} else {
			answered++
			out = append(out, res.frames...)
		}
	}
	if answered == 0 {
		return nil, firstErr
	}
	return out, nil
}

// ModelLists is the model lists of every datasource of the type as one list of frames (query: the modelList query,
// with its check). The union is partial, and a last frame with Partial set says so, when a datasource couldn't be
// queried, answered with no model at all (what a lost permission gives too) or says its own list is partial: what is
// missing from it may only be missing from the answers. An error when no datasource answered with models.
func (r *Router) ModelLists(ctx context.Context, query map[string]any) ([]frames.Frame, error) {
	return r.union(ctx, query, true)
}

// ModelListsAllowEmpty is ModelLists where a datasource that lists no model is a datasource that answered (an empty
// union is then an answer, not a failure): for the reader that asks whether one model is gone and can tell an empty
// answer from a lost permission some other way.
func (r *Router) ModelListsAllowEmpty(ctx context.Context, query map[string]any) ([]frames.Frame, error) {
	return r.union(ctx, query, false)
}

func (r *Router) union(ctx context.Context, query map[string]any, emptyIsPartial bool) ([]frames.Frame, error) {
	ds, err := r.Datasources(ctx)
	if err != nil {
		return nil, err
	}
	if len(ds) == 0 {
		return nil, errors.New("no AzX Health Models datasource")
	}
	results := r.read(ctx, uids(ds), query)
	var out []frames.Frame
	var firstErr error
	partialUnion, listed := false, 0
	for _, d := range ds {
		res := results[d.UID]
		switch {
		case res.err != nil:
			if firstErr == nil {
				firstErr = res.err
			}
			partialUnion = true
		case emptyIsPartial && len(ReadModelList(res.frames).IDs()) == 0:
			partialUnion = true
		default:
			listed++
			out = append(out, res.frames...)
		}
	}
	if listed == 0 {
		if firstErr == nil {
			firstErr = errors.New("no datasource lists any model")
		}
		return nil, firstErr
	}
	if partialUnion {
		out = append(out, frames.Frame{Partial: true, Cols: map[string][]any{}})
	}
	return out, nil
}

func uids(ds []Datasource) []string {
	out := make([]string, len(ds))
	for i, d := range ds {
		out[i] = d.UID
	}
	return out
}
