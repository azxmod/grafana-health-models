package healthmodels

import (
	"strings"
	"testing"
	"time"
)

func TestFormatDuration(t *testing.T) {
	for in, want := range map[string]string{
		"PT1M": "1 min", "PT5M": "5 min", "PT1H": "1 h", "PT1H30M": "1 h 30 min", "PT30S": "30 s", "P1D": "1 d",
		"PT0M": "0 s", "": "", "PT": "PT", "5m": "5m",
	} {
		if got := FormatDuration(in); got != want {
			t.Errorf("FormatDuration(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSignalInfo(t *testing.T) {
	logs := Signal{SignalKind: "LogAnalyticsQuery", SignalQuery: SignalQuery{
		QueryText: "AppRequests | summarize failed = countif(Success == false)", ValueColumnName: "failed",
		TimeGrain: "PT5M", RefreshInterval: "PT5M"}}
	if got, want := SignalInfo(logs), "**Query (KQL):**\n```\nAppRequests | summarize failed = countif(Success == false)\n```\n\n"+
		"**Value column:** `failed`\n\n**Time grain:** 5 min\n\n**Evaluated every:** 5 min"; got != want {
		t.Errorf("Log Analytics signal:\n%s\nwant:\n%s", got, want)
	}

	// Without a refresh interval: the API's default, a minute
	metric := Signal{SignalKind: "AzureResourceMetric", SignalQuery: SignalQuery{MetricNamespace: "Microsoft.Sql/servers/databases",
		MetricName: "cpu_percent", AggregationType: "Average", DimensionFilter: "Role eq 'primary'", TimeGrain: "PT1M"}}
	if got, want := SignalInfo(metric), "**Metric:** `cpu_percent` (Microsoft.Sql/servers/databases)\n\n**Aggregation:** Average\n\n"+
		"**Filter:** `Role eq 'primary'`\n\n**Time grain:** 1 min\n\n**Evaluated every:** 1 min"; got != want {
		t.Errorf("metric signal:\n%s\nwant:\n%s", got, want)
	}

	// With a signal definition that couldn't be read, the interval isn't known
	metric.SignalDefinitionName = "cpu"
	if got := SignalInfo(metric); strings.Contains(got, "Evaluated every") {
		t.Errorf("metric signal with an unread definition:\n%s\nwant no interval", got)
	}

	prom := Signal{SignalKind: "PrometheusMetricsQuery", SignalQuery: SignalQuery{QueryText: "up", RefreshInterval: "PT1H"}}
	if got, want := SignalInfo(prom), "**Query (PromQL):**\n```\nup\n```\n\n**Evaluated every:** 1 h"; got != want {
		t.Errorf("Prometheus signal:\n%s\nwant:\n%s", got, want)
	}

	// External signals (a nested model's too): nothing to say
	external := Signal{SignalKind: "External", Status: SignalStatus{AdditionalContext: "Synthetic check from 3 regions"}}
	if got := SignalInfo(external); got != "" {
		t.Errorf("external signal = %q, want none", got)
	}
}

func TestResultInfo(t *testing.T) {
	at := time.Date(2026, 5, 4, 11, 30, 0, 0, time.FixedZone("CEST", 2*3600))
	for _, c := range []struct {
		err, context string
		at           time.Time
		want         string
	}{
		{"", "", time.Time{}, ""},
		{"", "Synthetic check from 3 regions", at, "**Reported:** 2026-05-04 09:30:00 UTC\n\n**Context:** Synthetic check from 3 regions"},
		// The error first: it explains an Unknown state
		{"The query returned no data.", "", at, "**Error:** The query returned no data\\.\n\n**Reported:** 2026-05-04 09:30:00 UTC"},
		// A reporter's text is plain text, not Markdown
		{"", "# 1. *[link](http://x)* `x` <b>", time.Time{}, "**Context:** \\# 1\\. \\*\\[link\\]\\(http://x\\)\\* \\`x\\` \\<b\\>"},
	} {
		if got := ResultInfo(c.err, c.context, c.at); got != c.want {
			t.Errorf("ResultInfo(%q, %q, %v) = %q, want %q", c.err, c.context, c.at, got, c.want)
		}
	}
}
