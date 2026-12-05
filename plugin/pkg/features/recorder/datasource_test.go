package recorder

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
)

// fakeQueries answers recordModels per datasource: a model list and the snapshot, or an error.
type fakeQueries struct {
	uids   []string
	models map[string][]string
	snap   map[string]string
	fail   map[string]bool
}

func (f fakeQueries) Datasources(context.Context) ([]string, error) { return f.uids, nil }

func (f fakeQueries) QueryFramesBetween(context.Context, map[string]any, string, string) ([]frames.Frame, error) {
	return nil, errors.New("unexpected")
}

func (f fakeQueries) QueryFramesOn(_ context.Context, uid string, _ map[string]any, _, _ string) ([]frames.Frame, error) {
	if f.fail[uid] {
		return nil, errors.New("down")
	}
	list := frames.Frame{Name: "models", Cols: map[string][]any{}}
	for _, m := range f.models[uid] {
		list.Cols["model"] = append(list.Cols["model"], m)
	}
	out := []frames.Frame{list}
	if s, ok := f.snap[uid]; ok {
		out = append(out, frames.Frame{Name: "snapshot", Cols: map[string][]any{"body": {s}}})
	}
	return out, nil
}

// The recorder looks at the models of every datasource, a model once, and keeps each datasource's own list; a
// datasource that fails is left out for the round.
func TestModelsAreEveryDatasourcesAModelOnce(t *testing.T) {
	q := fakeQueries{uids: []string{"azxmod-healthmodels-datasource", "b", "c"},
		models: map[string][]string{"azxmod-healthmodels-datasource": {"/m/a"}, "b": {"/m/A", "/m/b"}},
		snap:   map[string]string{"azxmod-healthmodels-datasource": "one", "b": "two"},
		fail:   map[string]bool{"c": true}}
	list, err := FromDatasource{Q: q}.Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"/m/a", "/m/b"}; !slices.Equal(list.IDs, want) {
		t.Errorf("IDs = %v, want %v", list.IDs, want)
	}
	if string(list.Snapshots["azxmod-healthmodels-datasource"]) != "one" || string(list.Snapshots["b"]) != "two" || len(list.Snapshots) != 2 {
		t.Errorf("snapshots = %v", list.Snapshots)
	}
	if list.Complete {
		t.Error("a round without one datasource's answer is complete: it would forget what that datasource serves")
	}
	q.fail = nil
	if list, err = (FromDatasource{Q: q}).Models(context.Background()); err != nil || !list.Complete {
		t.Errorf("every datasource answered: complete = %v, %v", list.Complete, err)
	}
	q.fail = map[string]bool{"azxmod-healthmodels-datasource": true, "b": true, "c": true}
	if _, err := (FromDatasource{Q: q}).Models(context.Background()); err == nil {
		t.Error("every datasource failing is a failed list")
	}
}
