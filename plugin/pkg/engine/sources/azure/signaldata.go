package azurehm

import (
	"context"
	"errors"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// The data behind a signal's chart, read as the datasource's Azure identity (SignalDataReader). One rule per data
// source (docs/contributing/design/signal-charts.md):
//
//   - a Log Analytics query is replayed: its unchanged text runs once per chart point with `set query_now`
//     (signalreplay.go);
//   - an Azure resource metric is read from the metrics API (signalmetric.go);
//   - everything else, and either of those when it fails, is what the health model recorded for the signal
//     (getSignalHistory), named so in the legend.
//
// Only a signal with no recorded values in the range is a NotChartedError, which the chart shows as a note.

var (
	_ healthmodels.SignalQuerier    = (*Service)(nil)
	_ healthmodels.SignalDataReader = (*Service)(nil)
)

const (
	// maxChartPoints bounds a metric series: the time grain is raised until the range gives at most this many points.
	maxChartPoints = 600
	// defaultMetricWindow and defaultLogsWindow are a signal's window without a time grain.
	defaultMetricWindow = time.Minute
	defaultLogsWindow   = 5 * time.Minute
	// recordedLabel names a series that is the health model's own recorded values.
	recordedLabel = "recorded by the health model"
)

// errNoLiveData is why a signal is charted from its recorded values: no query for its kind, or none that can run.
type errNoLiveData string

func (e errNoLiveData) Error() string { return string(e) }

// DataQuery says every signal is read by the source: whatever the query can't give, the recorded values do.
func (s *Service) DataQuery(ctx context.Context, _ string, e healthmodels.Entity, sig healthmodels.Signal) (healthmodels.SignalDataQuery, error) {
	if q, _ := TranslateSignal(e.Properties.SignalGroups, sig); q.Kind == KindPromQL && q.Query != "" {
		return s.promDataQuery(ctx, q), nil
	}
	return healthmodels.SignalDataQuery{Reads: true}, nil
}

// SignalData is the values of signal sig over [from, to]: the query's, else the recorded ones.
func (s *Service) SignalData(ctx context.Context, modelID string, e healthmodels.Entity, sig healthmodels.Signal, from, to time.Time, interval time.Duration) (healthmodels.SignalSeries, error) {
	series, err := s.liveSeries(ctx, modelID, e, sig, from, to, interval)
	if err == nil || ctx.Err() != nil {
		return series, err
	}
	rec, rerr := s.recordedSeries(ctx, modelID, e.Name, sig.Name, from, to)
	if rerr != nil {
		return rec, rerr
	}
	if q, _ := TranslateSignal(e.Properties.SignalGroups, sig); q.Kind == KindPromQL {
		_, rec.Info = s.promDatasource(ctx, q.WorkspaceID)
	}
	if len(rec.Values) == 0 {
		return rec, healthmodels.NotChartedError{Note: "not charted: " + err.Error() + ", and the health model recorded no values for it in this range"}
	}
	return rec, nil
}

// liveSeries is the signal read from its service: replayed KQL or the metrics API.
func (s *Service) liveSeries(ctx context.Context, modelID string, e healthmodels.Entity, sig healthmodels.Signal, from, to time.Time, interval time.Duration) (healthmodels.SignalSeries, error) {
	q, reason := TranslateSignal(e.Properties.SignalGroups, sig)
	if reason != "" {
		return healthmodels.SignalSeries{}, errNoLiveData(trimNote(reason))
	}
	key := healthmodels.SettledKey{Source: sourceName, Model: modelID, Entity: e.Name, Signal: sig.Name}
	switch q.Kind {
	case KindMetric:
		return s.metricSeries(ctx, key, q, from, to, interval)
	case KindLogs:
		return s.replaySeries(ctx, key, q, from, to)
	}
	// PromQL is run by the browser through a Prometheus datasource (promDataQuery); this is the backend's own path
	// (an alert rule or a client that doesn't run it), which has the recorded values only
	_, note := s.promDatasource(ctx, q.WorkspaceID)
	return healthmodels.SignalSeries{}, errNoLiveData(cmpNote(note))
}

// recordedSeries is the values the health model recorded for a signal (getSignalHistory), numbers only.
func (s *Service) recordedSeries(ctx context.Context, modelID, entity, signal string, from, to time.Time) (healthmodels.SignalSeries, error) {
	get := s.history
	if get == nil {
		get = s.SignalHistory
	}
	pts, _, err := get(ctx, modelID, entity, signal, from, to)
	if err != nil {
		return healthmodels.SignalSeries{}, err
	}
	out := healthmodels.SignalSeries{Per: recordedLabel}
	for _, p := range pts {
		if p.Value != nil {
			out.Times = append(out.Times, p.OccurredAt)
			out.Values = append(out.Values, *p.Value)
		}
	}
	return out, nil
}

// cmpNote is the reason a PromQL signal has no live data of the backend's: the datasource is run by the browser.
func cmpNote(note string) string {
	if note == "" {
		return "its Prometheus datasource is queried in the browser"
	}
	return note
}

// trimNote is a translation reason without its "not charted: " prefix.
func trimNote(reason string) string {
	const p = "not charted: "
	if len(reason) > len(p) && reason[:len(p)] == p {
		return reason[len(p):]
	}
	return reason
}

func ptr[T any](v T) *T { return &v }

// cmpDuration is d, or def without one.
func cmpDuration(d, def time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return def
}

var errNoExact = errors.New("the metric can't be combined exactly across the dimension filter's series")
