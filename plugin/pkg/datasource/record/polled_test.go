package record

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// polledSource is a source with a poll: its Polled reads are what it reads itself, its other reads are what it would
// answer from a snapshot (different on purpose: the poll must not read those).
type polledSource struct{ copierSource }

func (polledSource) PollModels(context.Context) ([]healthmodels.Model, error) {
	return []healthmodels.Model{{ID: "az/shop", Name: "shop"}}, nil
}

func (p polledSource) PollModel(ctx context.Context, id string) (healthmodels.ModelSnapshot, error) {
	es, _ := p.copierSource.Entities(ctx, id)
	rs, _ := p.copierSource.Relationships(ctx, id)
	return healthmodels.ModelSnapshot{Entities: es, Relationships: rs}, nil
}

func (polledSource) ReadAt(context.Context, string) (time.Time, bool) { return time.Time{}, false }

func (polledSource) Models(context.Context) ([]healthmodels.Model, error) {
	return nil, context.Canceled // the snapshot's: not for the poll
}

func (polledSource) Entities(context.Context, string) ([]healthmodels.Entity, error) {
	return nil, context.Canceled
}

// The poll's queries carry the snapshot: the model list and the model's entities and relationships as JSON, read from
// the source itself.
func TestRecordQueriesCarryTheSnapshotOfAPolledSource(t *testing.T) {
	d := New(&core.Env{Sources: healthmodels.Sources{polledSource{copierSource{dstest.Source{Prefix: "az/", Model: "shop"}}}}})
	r := dstest.Query(t, d.Handlers(), `{"queryType":"recordModels"}`)
	if r.Error != nil || len(r.Frames) != 2 || r.Frames[1].Name != "snapshot" {
		t.Fatalf("%v %v", r.Error, r.Frames)
	}
	var models []healthmodels.Model
	if err := json.Unmarshal([]byte(dstest.Col(r.Frames[1], "body").At(0).(string)), &models); err != nil || len(models) != 1 || models[0].ID != "az/shop" {
		t.Errorf("models snapshot = %v, %v", dstest.Col(r.Frames[1], "body").At(0), err)
	}

	r = dstest.Query(t, d.Handlers(), `{"queryType":"recordEntities","modelId":"az/shop"}`)
	if r.Error != nil || len(r.Frames) != 3 || r.Frames[0].Rows() != 2 || r.Frames[2].Name != "snapshot" {
		t.Fatalf("%v %v", r.Error, r.Frames)
	}
	var snap healthmodels.ModelSnapshot
	if err := json.Unmarshal([]byte(dstest.Col(r.Frames[2], "body").At(0).(string)), &snap); err != nil || len(snap.Entities) != 2 || len(snap.Relationships) != 1 {
		t.Errorf("model snapshot = %v, %v", dstest.Col(r.Frames[2], "body").At(0), err)
	}
}

type noModels struct{ polledSource }

func (noModels) PollModels(context.Context) ([]healthmodels.Model, error) { return nil, nil }

// A source with a poll that lists no model still sends its list (empty), so the app replaces the stored one and
// forgets the snapshots of models that are gone.
func TestRecordModelsSendsAnEmptyListOfAPolledSource(t *testing.T) {
	d := New(&core.Env{Sources: healthmodels.Sources{noModels{polledSource{copierSource{dstest.Source{Prefix: "az/", Model: "shop"}}}}}})
	r := dstest.Query(t, d.Handlers(), `{"queryType":"recordModels"}`)
	if r.Error != nil || len(r.Frames) != 2 || dstest.Col(r.Frames[1], "body").At(0) != "[]" {
		t.Fatalf("%v %v", r.Error, r.Frames)
	}
}
