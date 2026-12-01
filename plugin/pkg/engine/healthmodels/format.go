package healthmodels

import (
	"bytes"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Labels and formatting that follow the portal's entity details pane.

var signalKindLabels = map[string]string{
	"AzureResourceMetric":     "Azure resource metric",
	"LogAnalyticsQuery":       "Log Analytics query",
	"PrometheusMetricsQuery":  "Azure Monitor workspace query",
	"External":                "External",
	"AzureResourceHealth":     "Resource health",
	SignalKindDatasourceQuery: "Datasource query",
}

// SignalKindLabel names a signal kind like the portal: "Azure resource metric", "Log Analytics query", …
func SignalKindLabel(kind string) string {
	if l, ok := signalKindLabels[kind]; ok {
		return l
	}
	return kind
}

var unitSuffixes = map[string]string{
	"Percent": " %", "MilliSeconds": " ms", "Seconds": " s", "Count": "",
	"CountPerSecond": "/s", "BytesPerSecond": "/s",
}

var grafanaUnits = map[string]string{
	"Percent": "percent", "Bytes": "bytes", "MilliSeconds": "ms", "Seconds": "s", "Count": "short",
	"CountPerSecond": "cps", "BytesPerSecond": "Bps",
}

// GrafanaUnit maps a signal's dataUnit to a Grafana unit ID; "" when there is no match.
func GrafanaUnit(dataUnit string) string {
	return grafanaUnits[dataUnit]
}

// FormatValue renders a value with its unit like the portal: "4 %", "~0.17 %", "12,000", "3.19 MiB".
// Values rounded to two decimals are marked with "~".
func FormatValue(v float64, unit string) string {
	if unit == "Bytes" || unit == "BytesPerSecond" {
		return formatBytes(v) + unitSuffixes[unit]
	}
	suffix, ok := unitSuffixes[unit]
	if !ok && unit != "" {
		suffix = " " + unit
	}
	return formatNumber(v) + suffix
}

func formatNumber(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return groupThousands(strconv.FormatInt(int64(v), 10))
	}
	r := math.Round(v*100) / 100
	s := strconv.FormatFloat(r, 'f', -1, 64)
	if r != v {
		return "~" + s
	}
	return s
}

func groupThousands(digits string) string {
	sign := ""
	if strings.HasPrefix(digits, "-") {
		sign, digits = "-", digits[1:]
	}
	var b strings.Builder
	for i, c := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return sign + b.String()
}

func formatBytes(v float64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}
	i := 0
	for math.Abs(v) >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) + " " + units[i]
}

var operatorSymbols = map[string]string{
	"GreaterThan": ">", "GreaterThanOrEqual": ">=", "LessThan": "<", "LessThanOrEqual": "<=", "Equal": "=", "NotEqual": "!=",
}

// FormatRule renders an evaluation rule like the portal: "> 75 %", "dynamic (High)", or "–".
func FormatRule(r *Rule, unit string) string {
	if r == nil {
		return "–"
	}
	if r.Operator == "Dynamic" {
		sensitivity := r.Sensitivity
		if sensitivity == "" {
			sensitivity = "Medium"
		}
		return "dynamic (" + sensitivity + ")"
	}
	op, ok := operatorSymbols[r.Operator]
	if !ok {
		op = r.Operator
	}
	if r.Threshold == nil {
		return op
	}
	return op + " " + strings.TrimPrefix(FormatValue(*r.Threshold, unit), "~")
}

var isoDuration = regexp.MustCompile(`^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

// FormatDuration renders an ISO 8601 duration like the portal: "PT5M" is "5 min", "PT1H30M" "1 h 30 min"; anything
// else as it is.
func FormatDuration(d string) string {
	m := isoDuration.FindStringSubmatch(d)
	if m == nil || d == "P" || strings.HasSuffix(d, "T") {
		return d
	}
	var parts []string
	for i, unit := range []string{"d", "h", "min", "s"} {
		if n := strings.TrimLeft(m[i+1], "0"); n != "" {
			parts = append(parts, n+" "+unit)
		}
	}
	if len(parts) == 0 {
		return "0 s"
	}
	return strings.Join(parts, " ")
}

// ParseDuration reads an ISO 8601 duration of days, hours, minutes and seconds ("PT1M", "P1DT12H"); ok is false
// for anything else.
func ParseDuration(d string) (time.Duration, bool) {
	m := isoDuration.FindStringSubmatch(d)
	if m == nil || d == "P" || strings.HasSuffix(d, "T") {
		return 0, false
	}
	var total time.Duration
	for i, unit := range []time.Duration{24 * time.Hour, time.Hour, time.Minute, time.Second} {
		if m[i+1] != "" {
			n, err := strconv.Atoi(m[i+1])
			if err != nil {
				return 0, false
			}
			total += time.Duration(n) * unit
		}
	}
	return total, true
}

// queryLanguages names the language of each query signal kind's query text.
var queryLanguages = map[string]string{"LogAnalyticsQuery": "KQL", "PrometheusMetricsQuery": "PromQL"}

// infoLines builds the Markdown of SignalInfo and ResultInfo: one "**Label:** value" paragraph per value set.
type infoLines []string

func (l *infoLines) add(label, value string) {
	if value != "" {
		*l = append(*l, "**"+label+":** "+value)
	}
}

func (l infoLines) String() string { return strings.Join(l, "\n\n") }

// SignalInfo describes how a signal is evaluated, like the info next to a signal's name in the portal, in
// Markdown: its query (or metric, aggregation and filter), value column, time grain and how often it's evaluated.
// "" when there's nothing to say (external signals, Resource Health, a nested model's signal).
func SignalInfo(s Signal) string {
	var lines infoLines
	add := lines.add
	code := func(v string) string {
		if v == "" {
			return ""
		}
		return "`" + strings.ReplaceAll(v, "`", "'") + "`"
	}
	if lang, ok := queryLanguages[s.SignalKind]; ok && s.QueryText != "" {
		lines = append(lines, "**Query ("+lang+"):**\n```\n"+strings.ReplaceAll(s.QueryText, "```", "'''")+"\n```")
	}
	if s.Datasource != nil {
		ds := code(s.Datasource.UID)
		if s.Datasource.Type != "" {
			ds = s.Datasource.Type + " (" + ds + ")"
		}
		add("Datasource", ds)
	}
	if len(s.Query) > 0 {
		var pretty bytes.Buffer
		if json.Indent(&pretty, s.Query, "", "  ") != nil {
			pretty.Reset()
			pretty.Write(s.Query)
		}
		lines = append(lines, "**Query:**\n```json\n"+strings.ReplaceAll(pretty.String(), "```", "'''")+"\n```")
		if s.Reducer != "" {
			add("Reduced by", s.Reducer)
		}
	}
	if s.MetricName != "" {
		metric := code(s.MetricName)
		if s.MetricNamespace != "" {
			metric += " (" + s.MetricNamespace + ")"
		}
		add("Metric", metric)
		add("Aggregation", s.AggregationType)
		add("Filter", code(s.DimensionFilter))
	}
	add("Value column", code(s.ValueColumnName))
	if s.TimeGrain != "" {
		add("Time grain", FormatDuration(s.TimeGrain))
	}
	switch {
	case s.RefreshInterval != "":
		add("Evaluated every", FormatDuration(s.RefreshInterval))
	case (s.QueryText != "" || s.MetricName != "") && s.SignalDefinitionName == "":
		// The API's default; with a signal definition (that couldn't be read) the interval isn't known
		add("Evaluated every", FormatDuration("PT1M"))
	}
	return lines.String()
}

// ResultInfo describes a signal's latest result, like the info next to its result in the portal, in Markdown: the
// error that kept it from being evaluated, when it was reported (UTC) and the context its reporter added (an
// external report's, Resource Health's summary). "" when there's none of these.
// The reporters' texts are shown as they are (escaped: plain text, not Markdown).
func ResultInfo(err, context string, reportedAt time.Time) string {
	var lines infoLines
	lines.add("Error", EscapeMarkdown(err))
	if !reportedAt.IsZero() {
		lines.add("Reported", reportedAt.UTC().Format("2006-01-02 15:04:05")+" UTC")
	}
	lines.add("Context", EscapeMarkdown(context))
	return lines.String()
}

// markdownEscaper backslash-escapes the punctuation Markdown gives a meaning (CommonMark allows escaping any).
var markdownEscaper = func() *strings.Replacer {
	var pairs []string
	for _, c := range "\\`*_{}[]<>()#+-.!|~" {
		pairs = append(pairs, string(c), "\\"+string(c))
	}
	return strings.NewReplacer(pairs...)
}()

func EscapeMarkdown(s string) string { return markdownEscaper.Replace(s) }
