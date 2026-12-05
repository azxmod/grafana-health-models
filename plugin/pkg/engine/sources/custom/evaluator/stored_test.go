package evaluator

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
)

type storedList []custom.Stored

func (s storedList) StoredModels(context.Context) ([]custom.Stored, error) { return s, nil }

// A model made through the API, with no folder, is evaluated like a file's: its signals run, its states roll up and
// its changes are stored.
func TestEvaluatorEvaluatesAModelMadeThroughTheAPI(t *testing.T) {
	var v any
	if err := yaml.Unmarshal([]byte(model("shop")), &v); err != nil {
		t.Fatal(err)
	}
	def, _ := json.Marshal(v)
	src := custom.New("")
	src.SetStored(storedList{{Name: "shop", Rev: 1, Definition: def}})
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	runs := 0
	q := func(_ context.Context, ds healthmodels.DatasourceRef, _ json.RawMessage, _, _ time.Time) ([]float64, error) {
		runs++
		return []float64{2}, nil
	}
	store := &fakeStore{}
	ev := NewEvaluator(src, q, store)
	ev.now = func() time.Time { return now }
	ev.Step(context.Background())
	st, err := ev.States(context.Background(), "shop")
	if err != nil || runs != 1 || st["web"].State != "Unhealthy" || st["shop"].State != "Unhealthy" {
		t.Fatalf("states %v, %v after %d runs", st, err, runs)
	}
	status := ev.Status(context.Background())
	if len(status.Models) != 1 || status.Models[0].Source != "api" || status.Dir != "" {
		t.Errorf("status = %+v", status)
	}
}

// The folder's models keep evaluating while the stored ones are unknown (the app's state can't be read): the others are
// not taken for removed, and a read that works later adds them.
func TestEvaluatorStepsFolderModelsWhileTheStoredOnesAreUnknown(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "shop.yaml", model("shop"))
	src := custom.New(dir)
	src.Rescan = 0
	down := errors.New("the database is still opening")
	var fail atomic.Bool
	fail.Store(true)
	src.SetStored(readStored(func(context.Context) ([]custom.Stored, error) {
		if fail.Load() {
			return nil, down
		}
		var v any
		_ = yaml.Unmarshal([]byte(model("orders")), &v)
		def, _ := json.Marshal(v)
		return []custom.Stored{{Name: "orders", Rev: 1, Definition: def}}, nil
	}))
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	q := func(context.Context, healthmodels.DatasourceRef, json.RawMessage, time.Time, time.Time) ([]float64, error) {
		return []float64{2}, nil
	}
	ev := NewEvaluator(src, q, &fakeStore{})
	ev.now = func() time.Time { return now }
	ctx := context.Background()
	ev.Step(ctx)
	if st, err := ev.States(ctx, "shop"); err != nil || st["web"].State != "Unhealthy" {
		t.Fatalf("the folder model: %v, %v", st, err)
	}
	if _, err := ev.States(ctx, "orders"); err == nil {
		t.Error("a stored model that is not known has states")
	}
	status := ev.Status(ctx)
	if len(status.Models) != 1 || len(status.Invalid) != 1 || !strings.Contains(status.Invalid[0].Errors[0], "not read yet") {
		t.Errorf("status = %+v", status)
	}
	fail.Store(false)
	now = now.Add(time.Minute)
	ev.Step(ctx)
	if st, err := ev.States(ctx, "orders"); err != nil || st["web"].State != "Unhealthy" {
		t.Errorf("the stored model once known: %v, %v", st, err)
	}
}

type readStored func(context.Context) ([]custom.Stored, error)

func (f readStored) StoredModels(ctx context.Context) ([]custom.Stored, error) { return f(ctx) }
