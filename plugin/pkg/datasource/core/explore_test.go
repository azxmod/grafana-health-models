package core

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestExploreLink(t *testing.T) {
	const (
		workspace = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shop/providers/Microsoft.OperationalInsights/workspaces/logs"
		account   = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shop/providers/Microsoft.Storage/storageAccounts/shop"
	)
	var g healthmodels.SignalGroups
	if err := json.Unmarshal([]byte(`{"azureLogAnalytics":{"logAnalyticsWorkspaceResourceId":"`+workspace+`"},
		"azureResource":{"azureResourceId":"`+account+`/blobServices/default"}}`), &g); err != nil {
		t.Fatal(err)
	}
	from, to := time.UnixMilli(1000), time.UnixMilli(2000)
	query := func(link string) map[string]any {
		t.Helper()
		u, err := url.Parse(link)
		if err != nil || u.Path != "/explore" {
			t.Fatalf("link %q: %v", link, err)
		}
		var panes map[string]struct {
			Datasource string            `json:"datasource"`
			Queries    []map[string]any  `json:"queries"`
			Range      map[string]string `json:"range"`
		}
		if err := json.Unmarshal([]byte(u.Query().Get("panes")), &panes); err != nil || len(panes["signal"].Queries) != 1 {
			t.Fatalf("panes %q: %v", u.Query().Get("panes"), err)
		}
		p := panes["signal"]
		if p.Datasource != "azmon" || p.Range["from"] != "1000" || p.Range["to"] != "2000" {
			t.Errorf("pane %+v; want the datasource and the time range", p)
		}
		return p.Queries[0]
	}

	logs := healthmodels.Signal{SignalKind: "LogAnalyticsQuery", SignalQuery: healthmodels.SignalQuery{QueryText: "StorageBlobLogs | count"}}
	link, unfiltered := exploreLink("azmon", g, logs, from, to)
	q := query(link)
	la := q["azureLogAnalytics"].(map[string]any)
	if q["queryType"] != "Azure Log Analytics" || la["query"] != "StorageBlobLogs | count" ||
		la["resources"].([]any)[0] != workspace || unfiltered != "" {
		t.Errorf("logs query %+v", q)
	}

	metric := healthmodels.Signal{SignalKind: "AzureResourceMetric", SignalQuery: healthmodels.SignalQuery{
		MetricNamespace: "Microsoft.Storage/storageAccounts/blobServices", MetricName: "Transactions",
		AggregationType: "Total", TimeGrain: "PT5M", DimensionFilter: "ApiName eq 'GetBlob'"}}
	link, unfiltered = exploreLink("azmon", g, metric, from, to)
	q = query(link)
	am := q["azureMonitor"].(map[string]any)
	resource := am["resources"].([]any)[0].(map[string]any)
	if q["queryType"] != "Azure Monitor" || am["metricName"] != "Transactions" || am["aggregation"] != "Total" ||
		resource["resourceName"] != "shop/default" || resource["metricNamespace"] != "Microsoft.Storage/storageAccounts/blobServices" ||
		resource["resourceGroup"] != "shop" || !strings.Contains(link, "GetBlob") || unfiltered != "" {
		t.Errorf("metric query %+v", q)
	}

	metric.DimensionFilter = "ApiName eq 'GetBlob' or ApiName eq 'PutBlob'"
	if _, unfiltered = exploreLink("azmon", g, metric, from, to); unfiltered != metric.DimensionFilter {
		t.Errorf("unfiltered = %q; want the filter it can't apply", unfiltered)
	}
	for _, s := range []healthmodels.Signal{{SignalKind: "PrometheusMetricsQuery", SignalQuery: healthmodels.SignalQuery{QueryText: "up"}},
		{SignalKind: "External"}} {
		if link, _ := exploreLink("azmon", g, s, from, to); link != "" {
			t.Errorf("%s: link %q; want none", s.SignalKind, link)
		}
	}
	if link, _ := exploreLink("", g, logs, from, to); link != "" {
		t.Errorf("no datasource: link %q; want none", link)
	}
}
