package core

import (
	"cmp"
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// azureMonitorType is Grafana's Azure Monitor datasource, which the signals link to (the datasource's
// azureMonitorDatasource setting): it reads the same logs and metrics the signals evaluate.
const azureMonitorType = "grafana-azure-monitor-datasource"

// metricFilterPattern is a dimension filter in the metrics API's $filter syntax, the only one turned into the
// query's dimension filter: Name eq 'value'.
var metricFilterPattern = regexp.MustCompile(`^\s*([A-Za-z0-9_.]+)\s+eq\s+'([^']*)'\s*$`)

// exploreLink is a link to Explore with a signal's own query on the Azure Monitor datasource dsUID, for from-to:
// a Log Analytics signal's KQL on its workspace, a metric signal's metric, aggregation and time grain on its
// resource. Other kinds (Prometheus: the Azure Monitor datasource has no PromQL; external) have none: "".
// unfiltered is a dimension filter the query leaves out (not in the metrics API's syntax).
func exploreLink(dsUID string, g healthmodels.SignalGroups, s healthmodels.Signal, from, to time.Time) (link, unfiltered string) {
	if dsUID == "" {
		return "", ""
	}
	var query map[string]any
	switch s.SignalKind {
	case "LogAnalyticsQuery":
		if g.AzureLogAnalytics == nil || g.AzureLogAnalytics.LogAnalyticsWorkspaceResourceID == "" || s.QueryText == "" {
			return "", ""
		}
		query = map[string]any{"queryType": "Azure Log Analytics", "azureLogAnalytics": map[string]any{
			"query": s.QueryText, "resources": []string{g.AzureLogAnalytics.LogAnalyticsWorkspaceResourceID},
			"resultFormat": "table", "dashboardTime": true, "timeColumn": "TimeGenerated"}}
	case "AzureResourceMetric":
		if g.AzureResource == nil || s.MetricName == "" {
			return "", ""
		}
		resource, ok := metricResource(g.AzureResource.AzureResourceID)
		if !ok {
			return "", ""
		}
		metric := map[string]any{"resources": []any{resource}, "metricNamespace": cmp.Or(s.MetricNamespace, resource["metricNamespace"]),
			"metricName": s.MetricName, "aggregation": s.AggregationType, "timeGrain": cmp.Or(s.TimeGrain, "auto")}
		if s.DimensionFilter != "" {
			if m := metricFilterPattern.FindStringSubmatch(s.DimensionFilter); m != nil {
				metric["dimensionFilters"] = []any{map[string]any{"dimension": m[1], "operator": "eq", "filters": []string{m[2]}}}
			} else {
				unfiltered = s.DimensionFilter
			}
		}
		query = map[string]any{"queryType": "Azure Monitor", "subscription": resource["subscription"], "azureMonitor": metric}
	default:
		return "", ""
	}
	query["refId"] = "A"
	query["datasource"] = map[string]string{"type": azureMonitorType, "uid": dsUID}
	panes, _ := json.Marshal(map[string]any{"signal": map[string]any{
		"datasource": dsUID, "queries": []any{query},
		"range": map[string]string{"from": strconv.FormatInt(from.UnixMilli(), 10), "to": strconv.FormatInt(to.UnixMilli(), 10)}}})
	return "/explore?" + url.Values{"schemaVersion": {"1"}, "panes": {string(panes)}}.Encode(), unfiltered
}

// ExploreTitle is the link's title (and the signals table's cell).
func ExploreTitle(unfiltered string) string {
	if unfiltered != "" {
		return "Explore, without the dimension filter " + unfiltered
	}
	return "Explore"
}

// Explore returns the entity's signals' links to Explore for the query's time range: a Log Analytics or metric signal
// on the Azure Monitor datasource, and any other signal whose source gives it a datasource and a query (DataQuery:
// a PromQL signal's Prometheus datasource, a custom signal's own). Nil when neither can link: no Azure Monitor
// datasource is set (or its setting can't be read: the links are a nice-to-have) and the model's source has no signal
// queries. The signals need what they take from their signal definitions (withDefinitions).
func (d *Env) Explore(ctx context.Context, modelID string, e *healthmodels.Entity, dq backend.DataQuery) func(healthmodels.Signal) (string, string) {
	uid := d.AzureMonitor
	if uid == "" && d.App != nil {
		if settings, err := d.App.Get(ctx); err == nil {
			uid = settings.AzureMonitorDatasource
		}
	}
	queries := d.Opt().HasSignalQueries(modelID)
	if uid == "" && !queries {
		return nil
	}
	g := e.Properties.SignalGroups
	return func(s healthmodels.Signal) (string, string) {
		if link, unfiltered := exploreLink(uid, g, s, dq.TimeRange.From, dq.TimeRange.To); link != "" || !queries {
			return link, unfiltered
		}
		return d.queryExploreLink(ctx, modelID, e, s, dq), ""
	}
}

// queryExploreLink is a signal's link to Explore on the datasource its source charts it through (SignalQuerier.DataQuery
// says which, with the query); "" when there is none.
func (d *Env) queryExploreLink(ctx context.Context, modelID string, e *healthmodels.Entity, s healthmodels.Signal, dq backend.DataQuery) string {
	q, err := d.Opt().DataQuery(ctx, modelID, *e, s)
	if err != nil || q.Datasource == nil || q.Datasource.UID == "" || len(q.Query) == 0 {
		return ""
	}
	var query map[string]any
	if json.Unmarshal(q.Query, &query) != nil {
		return ""
	}
	query["refId"] = "A"
	query["datasource"] = map[string]string{"type": q.Datasource.Type, "uid": q.Datasource.UID}
	panes, _ := json.Marshal(map[string]any{"signal": map[string]any{
		"datasource": q.Datasource.UID, "queries": []any{query},
		"range": map[string]string{"from": strconv.FormatInt(dq.TimeRange.From.UnixMilli(), 10), "to": strconv.FormatInt(dq.TimeRange.To.UnixMilli(), 10)}}})
	return "/explore?" + url.Values{"schemaVersion": {"1"}, "panes": {string(panes)}}.Encode()
}

// WithDefinitions fills in what the entity's signals take from their signal definitions (the source's, if it has
// them); without them a signal has no query to show or link (a nice-to-have).
func (d *Env) WithDefinitions(ctx context.Context, modelID string, e *healthmodels.Entity) {
	if err := d.Opt().WithDefinitions(ctx, modelID, e); err != nil {
		log.DefaultLogger.Warn("Reading the signal definitions failed", "error", err)
	}
}

// metricResource splits a resource ID the way the Azure Monitor datasource's metrics query names a resource:
// subscription, resource group, the resource type as namespace and the name (child names joined by "/").
func metricResource(id string) (map[string]string, bool) {
	parts := strings.Split(strings.Trim(id, "/"), "/")
	// subscriptions/<s>/resourceGroups/<g>/providers/<ns>/<type>/<name>[/<type>/<name>]…
	if len(parts) < 8 || len(parts)%2 != 0 || !strings.EqualFold(parts[0], "subscriptions") ||
		!strings.EqualFold(parts[2], "resourceGroups") || !strings.EqualFold(parts[4], "providers") {
		return nil, false
	}
	types, names := []string{parts[5]}, []string{}
	for i := 6; i < len(parts); i += 2 {
		types, names = append(types, parts[i]), append(names, parts[i+1])
	}
	return map[string]string{"subscription": parts[1], "resourceGroup": parts[3],
		"metricNamespace": strings.Join(types, "/"), "resourceName": strings.Join(names, "/")}, true
}
