package signalchart

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// signalSource has one entity with one signal (Degraded above 5, Unhealthy above 20, in percent) and, by Mode, its
// own datasource ("ds"), reads its data itself ("reads") or has no chart ("note").
type signalSource struct {
	dstest.Source
	Mode string
}

func (s signalSource) Entity(_ context.Context, _, name string) (*healthmodels.Entity, error) {
	var e healthmodels.Entity
	_ = json.Unmarshal([]byte(`{"name": "web", "properties": {"signalGroups": {"datasources": {"signals": [{"name": "errors", "displayName": "Errors",
		"dataUnit": "Percent", "evaluationRules": {"degradedRule": {"operator": "GreaterThan", "threshold": 5},
		"unhealthyRule": {"operator": "GreaterThan", "threshold": 20}}}]}}}}`), &e)
	return &e, nil
}

func (s signalSource) DataQuery(_ context.Context, _ string, _ healthmodels.Entity, _ healthmodels.Signal) (healthmodels.SignalDataQuery, error) {
	switch s.Mode {
	case "ds":
		return healthmodels.SignalDataQuery{Datasource: &healthmodels.DatasourceRef{Type: "prometheus", UID: "prom"}, Query: json.RawMessage(`{"expr":"up"}`)}, nil
	case "reads":
		return healthmodels.SignalDataQuery{Reads: true}, nil
	}
	return healthmodels.SignalDataQuery{Note: "not charted: test"}, nil
}

func (s signalSource) SignalData(_ context.Context, _ string, _ healthmodels.Entity, _ healthmodels.Signal, from, _ time.Time, _ time.Duration) (healthmodels.SignalSeries, error) {
	if s.Mode == "note" {
		return healthmodels.SignalSeries{}, healthmodels.NotChartedError{Note: "not charted: several series"}
	}
	return healthmodels.SignalSeries{Times: []time.Time{from, from.Add(time.Minute)}, Values: []float64{1, 30}, Per: "per 5 min, averaged over 15 min buckets"}, nil
}

func views(mode string) *Views {
	return New(&core.Env{Sources: healthmodels.Sources{signalSource{dstest.Source{Prefix: "m/", Model: "shop"}, mode}}})
}

func TestSignalQueryResolves(t *testing.T) {
	q, err := views("ds").SignalQuery(context.Background(), "m/shop", "web", "errors")
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(q)
	for _, want := range []string{`"title":"Errors"`, `"unit":"percent"`, `"datasource":{"type":"prometheus","uid":"prom"}`, `"query":{"expr":"up"}`,
		`"#FFBF00"`, `"#F2495C"`, `"value":5`, `"value":20`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("%s lacks %s", out, want)
		}
	}
	for mode, want := range map[string]string{"reads": `"reads":true`, "note": `"note":"not charted: test"`} {
		q, _ = views(mode).SignalQuery(context.Background(), "m/shop", "web", "errors")
		if out, _ = json.Marshal(q); !strings.Contains(string(out), want) {
			t.Errorf("%s: %s lacks %s", mode, out, want)
		}
	}
	if _, err := views("ds").SignalQuery(context.Background(), "m/shop", "web", "nope"); err == nil {
		t.Error("an unknown signal is an error")
	}
}

func dq() backend.DataQuery {
	now := time.Now()
	return backend.DataQuery{TimeRange: backend.TimeRange{From: now.Add(-time.Hour), To: now}, Interval: time.Minute, MaxDataPoints: 100}
}

func TestSignalDataFrame(t *testing.T) {
	v := views("reads")
	frames, err := v.signalData(context.Background(), core.Query{ModelID: "m/shop", Entity: "web", Signal: "errors"}, dq())
	if err != nil {
		t.Fatal(err)
	}
	f := frames[0]
	cfg := dstest.Col(f, "Value").Config
	if f.Rows() != 2 || cfg.Unit != "percent" || cfg.Thresholds == nil || len(cfg.Thresholds.Steps) != 3 || !strings.HasPrefix(cfg.DisplayNameFromDS, "Errors") {
		t.Errorf("frame %v config %+v; want 2 rows, the unit, 3 threshold steps and the name", f.Rows(), cfg)
	}
}

// A point the source couldn't read (NaN) is a null in the frame, a gap in the line.
func TestSignalDataFrameGap(t *testing.T) {
	at := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	f := signalDataFrame(healthmodels.Signal{Name: "s"}, healthmodels.SignalSeries{
		Times: []time.Time{at, at.Add(time.Minute), at.Add(2 * time.Minute)}, Values: []float64{1, math.NaN(), 3}})
	v, ok := dstest.Col(f, "Value").At(1).(*float64)
	if !ok || v != nil || dstest.Col(f, "Value").At(0).(*float64) == nil {
		t.Errorf("fields %v; want a nil in the middle", dstest.Col(f, "Value"))
	}
}

func TestSignalDataFrameName(t *testing.T) {
	frames, err := views("reads").signalData(context.Background(), core.Query{ModelID: "m/shop", Entity: "web", Signal: "errors"}, dq())
	if err != nil {
		t.Fatal(err)
	}
	if got := dstest.Col(frames[0], "Value").Config.DisplayNameFromDS; got != "Errors (per 5 min, averaged over 15 min buckets)" {
		t.Errorf("name = %q; want the bucket note in it", got)
	}
}

// A signal that can't be charted so that it matches the model is a series named by the note, not an error.
func TestSignalDataNotCharted(t *testing.T) {
	frames, err := views("note").signalData(context.Background(), core.Query{ModelID: "m/shop", Entity: "web", Signal: "errors"}, dq())
	if err != nil {
		t.Fatal(err)
	}
	f := frames[0]
	if f.Rows() != 1 || dstest.Col(f, "Value").Config.DisplayNameFromDS != "not charted: several series" || dstest.Col(f, "Value").At(0).(*float64) != nil ||
		len(f.Meta.Notices) != 1 || f.Meta.Notices[0].Text != "not charted: several series" {
		t.Errorf("frame %+v; want one empty point named by the note, and the note as a notice", f)
	}
}
