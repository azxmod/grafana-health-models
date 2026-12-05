// Package dstest has what the datasource's tests share: the fake model sources (Source, AzureLike), the settings and
// windows fixtures, and a query helper for one view's handlers. Tests only.
package dstest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Source owns the IDs starting with Prefix: one model, entities named after the source.
type Source struct{ Prefix, Model string }

var _ healthmodels.Source = Source{}

func (f Source) Owns(id string) bool { return strings.HasPrefix(id, f.Prefix) }
func (f Source) Models(context.Context) ([]healthmodels.Model, error) {
	return []healthmodels.Model{{ID: f.Prefix + f.Model, Name: f.Model}}, nil
}
func (f Source) ModelName(id string) string { return strings.TrimPrefix(id, f.Prefix) }
func (f Source) Entities(context.Context, string) ([]healthmodels.Entity, error) {
	return []healthmodels.Entity{{Name: f.Model}}, nil
}
func (f Source) Entity(_ context.Context, _, name string) (*healthmodels.Entity, error) {
	return &healthmodels.Entity{Name: name}, nil
}
func (f Source) Relationships(context.Context, string) ([]healthmodels.Relationship, error) {
	return nil, nil
}
func (f Source) EntityHistory(context.Context, string, string, time.Time, time.Time) (string, []healthmodels.Transition, string, error) {
	return "Healthy", nil, "Healthy", nil
}
func (f Source) SignalHistory(context.Context, string, string, string, time.Time, time.Time) ([]healthmodels.SignalPoint, healthmodels.Stats, error) {
	return nil, healthmodels.Stats{}, nil
}

// Settings are the app's settings as its reader would return them (core.SettingsGetter), without asking the app.
type Settings appdata.AppSettings

func (s Settings) Get(context.Context) (appdata.AppSettings, error) {
	return appdata.AppSettings(s), nil
}

// Windows are the app's maintenance windows for every model (core.WindowsReader), without asking the app.
type Windows []maintenance.Window

func (w Windows) Windows(context.Context, string) ([]maintenance.Window, error) { return w, nil }

// Query runs one query (its JSON) through the view's handlers over the last hour, as the datasource does without
// its routing (no model ID canonicalized, no blank-model rule): a bad query or a handler's error is the response's
// error.
func Query(t *testing.T, handlers map[string]core.Handler, json string) backend.DataResponse {
	t.Helper()
	dq := backend.DataQuery{RefID: "A", JSON: []byte(json), TimeRange: backend.TimeRange{From: time.Now().Add(-time.Hour), To: time.Now()}}
	q, err := core.ParseQuery(dq.JSON)
	if err != nil {
		return backend.ErrDataResponse(backend.StatusBadRequest, err.Error())
	}
	h, ok := handlers[q.QueryType]
	if !ok {
		t.Fatalf("no handler for %q", q.QueryType)
	}
	frames, err := h(context.Background(), q, dq)
	if err != nil {
		return backend.ErrDataResponse(backend.StatusBadRequest, err.Error())
	}
	return backend.DataResponse{Frames: frames}
}
