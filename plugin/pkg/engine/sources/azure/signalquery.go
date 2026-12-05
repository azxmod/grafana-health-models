package azurehm

import (
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// The translation of an Azure signal into a query, as data: what a metric, a Log Analytics or a Prometheus signal
// asks of its service. Pure: no reads, so the chart per signal (signaldata.go) and importing a model as a custom
// model (docs/contributing/design/custom-health-models.md) both use it. The signal must have its definition filled in
// (Service.WithDefinitions).

// QueryKind is the service a signal's query runs on.
type QueryKind string

const (
	// KindMetric: Azure Monitor metrics of an Azure resource.
	KindMetric QueryKind = "metric"
	// KindLogs: a KQL query on a Log Analytics workspace.
	KindLogs QueryKind = "logs"
	// KindPromQL: a PromQL query on an Azure Monitor workspace.
	KindPromQL QueryKind = "promql"
)

// SignalQuery is one signal's query. Which fields are set depends on Kind.
type SignalQuery struct {
	Kind QueryKind
	// TimeGrain is the signal's time grain, an ISO 8601 duration ("" for the service's default).
	TimeGrain string

	// Metric: the resource, the metric (Namespace "": the resource's own), its aggregation (Total, Average, Count,
	// Minimum, Maximum) and the dimension filter in the metrics API's $filter syntax.
	ResourceID, Namespace, Metric, Aggregation, DimensionFilter string

	// Logs and PromQL: the workspace's resource ID and the query. Logs: ValueColumn is the column with the value.
	WorkspaceID, Query, ValueColumn string
}

// TranslateSignal is the query of signal s in the signal groups g. ok is false with a reason (the note for the chart)
// when the signal has none: a kind without a query (external), or the group it belongs to missing what the query
// needs (the resource, the workspace).
func TranslateSignal(g healthmodels.SignalGroups, s healthmodels.Signal) (q SignalQuery, reason string) {
	switch s.SignalKind {
	case "AzureResourceMetric":
		if g.AzureResource == nil || g.AzureResource.AzureResourceID == "" {
			return q, "not charted: the signal's entity has no Azure resource"
		}
		if s.MetricName == "" {
			return q, "not charted: the signal has no metric"
		}
		return SignalQuery{Kind: KindMetric, TimeGrain: s.TimeGrain, ResourceID: g.AzureResource.AzureResourceID,
			Namespace: s.MetricNamespace, Metric: s.MetricName, Aggregation: s.AggregationType, DimensionFilter: s.DimensionFilter}, ""
	case "LogAnalyticsQuery":
		if g.AzureLogAnalytics == nil || g.AzureLogAnalytics.LogAnalyticsWorkspaceResourceID == "" {
			return q, "not charted: the signal's entity has no Log Analytics workspace"
		}
		if s.QueryText == "" {
			return q, "not charted: the signal has no query"
		}
		return SignalQuery{Kind: KindLogs, TimeGrain: s.TimeGrain, WorkspaceID: g.AzureLogAnalytics.LogAnalyticsWorkspaceResourceID,
			Query: s.QueryText, ValueColumn: s.ValueColumnName}, ""
	case "PrometheusMetricsQuery":
		if g.AzureMonitorWorkspace == nil || g.AzureMonitorWorkspace.AzureMonitorWorkspaceResourceID == "" {
			return q, "not charted: the signal's entity has no Azure Monitor workspace"
		}
		return SignalQuery{Kind: KindPromQL, TimeGrain: s.TimeGrain, WorkspaceID: g.AzureMonitorWorkspace.AzureMonitorWorkspaceResourceID,
			Query: s.QueryText}, ""
	}
	return q, "not charted: " + healthmodels.SignalKindLabel(s.SignalKind) + " signals have no query to run"
}

var isoDuration = regexp.MustCompile(`^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

// parseISODuration reads "PT5M", "PT1H", "P1D" (no years, months or weeks); 0 for anything else.
func parseISODuration(s string) time.Duration {
	m := isoDuration.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	var d time.Duration
	for i, unit := range []time.Duration{24 * time.Hour, time.Hour, time.Minute, time.Second} {
		if m[i+1] != "" {
			n, _ := strconv.Atoi(m[i+1])
			d += time.Duration(n) * unit
		}
	}
	return d
}

// metricGrains are the time grains the metrics API supports (Learn: Azure Monitor metrics aggregation and display).
var metricGrains = []struct {
	d   time.Duration
	iso string
}{{time.Minute, "PT1M"}, {5 * time.Minute, "PT5M"}, {15 * time.Minute, "PT15M"}, {30 * time.Minute, "PT30M"},
	{time.Hour, "PT1H"}, {6 * time.Hour, "PT6H"}, {12 * time.Hour, "PT12H"}, {24 * time.Hour, "P1D"}}

// metricGrain is the metrics API's time grain for a range: the signal's own, the interval the panel asks for, or
// the smallest that gives at most maxChartPoints points, whichever is largest. It returns the grain as the API's
// ISO 8601 duration and as a duration.
func metricGrain(signalGrain string, span, interval time.Duration) (string, time.Duration) {
	want := max(parseISODuration(signalGrain), interval, span/maxChartPoints, time.Minute)
	for _, g := range metricGrains {
		if g.d >= want {
			return g.iso, g.d
		}
	}
	return "P1D", 24 * time.Hour
}

// windowScale is what a count-like value over a bucket is multiplied by to say "per signal window": the thresholds
// are per the signal's own window (its time grain), so a bucket larger than it would inflate Total, Count and
// count() against them. 1 for a bucket that isn't larger.
func windowScale(window, bucket time.Duration) float64 {
	if window <= 0 || bucket <= window {
		return 1
	}
	return float64(window) / float64(bucket)
}

// bucketNote says what a chart's values are when the bucket is larger than the signal's window: "per 5 min,
// averaged over 15-min buckets" for a count-like value (scaled to the window), "15-min buckets" for the others.
func bucketNote(window, bucket time.Duration, countLike bool) string {
	if window <= 0 || bucket <= window {
		return ""
	}
	if countLike {
		return "per " + durationText(window) + ", averaged over " + durationText(bucket) + " buckets"
	}
	return durationText(bucket) + " buckets"
}

// durationText is a duration as "5 min", "2 h", "1 d".
func durationText(d time.Duration) string {
	switch {
	case d >= 24*time.Hour && d%(24*time.Hour) == 0:
		return fmt.Sprintf("%d d", d/(24*time.Hour))
	case d >= time.Hour && d%time.Hour == 0:
		return fmt.Sprintf("%d h", d/time.Hour)
	}
	return fmt.Sprintf("%d min", int(d/time.Minute))
}
