package azurehm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/monitor/armmonitor"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// A metric signal's chart: the metrics API (armmonitor MetricsClient.List, a GET) over the entity's resource with the
// signal's namespace, metric, aggregation and dimension filter. A filter that matches several series is combined
// exactly per bucket (combineSeries); what the API doesn't offer for that is errNoExact, and the chart falls back to
// the recorded values.

// metricAggs are the metrics API's names of a signal's aggregation types; countLike ones grow with the bucket.
// own is the signal's aggregation as the API names it.
var metricAggs = map[string]struct {
	own       string
	countLike bool
}{
	"average": {"Average", false},
	"total":   {"Total", true},
	"count":   {"Count", true},
	"minimum": {"Minimum", false},
	"maximum": {"Maximum", false},
}

// metricWindowSlots is how many time grains a stored window of a metric chart holds: the chart's range is read in
// windows aligned to the epoch, so the settled ones are read from the plugin's store and only the live edge from Azure.
const metricWindowSlots = 96

// metricMaxRun is how many windows one call to the metrics API covers at most: a cold read of a range is one call, as it was
// before the store (the grain is raised until the range gives at most maxChartPoints buckets).
const metricMaxRun = 1000

// metricSettle is how old a metric bucket must be to be kept in the settled store: the metrics API takes a few minutes to
// have a bucket complete.
const metricSettle = 15 * time.Minute

// metricPoints is one window of a metric chart as it is stored: the buckets' times and values.
type metricPoints struct {
	Times  []time.Time
	Values []float64
}

func (s *Service) metricSeries(ctx context.Context, base healthmodels.SettledKey, q SignalQuery, from, to time.Time, interval time.Duration) (healthmodels.SignalSeries, error) {
	aggName := strings.ToLower(q.Aggregation)
	agg, ok := metricAggs[aggName]
	if !ok {
		aggName = "average"
		agg = metricAggs[aggName]
	}
	parts := strings.Split(q.ResourceID, "/") // "", subscriptions, <id>, …
	if len(parts) < 3 || !strings.EqualFold(parts[1], "subscriptions") {
		return healthmodels.SignalSeries{}, fmt.Errorf("%q is not an Azure resource ID", q.ResourceID)
	}
	// A nil credential: the client's HTTP client authenticates (azure.Client.ARMOptions)
	mc, err := armmonitor.NewMetricsClient(parts[2], nil, s.client.ARMOptions())
	if err != nil {
		return healthmodels.SignalSeries{}, azure.SDKError(err)
	}
	grain, bucket := metricGrain(q.TimeGrain, to.Sub(from), interval)
	now := s.now()
	window := cmpDuration(parseISODuration(q.TimeGrain), defaultMetricWindow)
	scale := 1.0
	if agg.countLike {
		scale = windowScale(window, bucket)
	}
	// The range is read in windows of metricWindowSlots buckets (a multiple of the grain, so the buckets line up); the
	// series is what the signal's metric, aggregation, filter and the chosen grain give, which is what the version says
	base.Kind = healthmodels.SettledMetric
	base.Version = replayKey(q.ResourceID, q.Namespace, q.Metric, aggName, q.DimensionFilter, q.TimeGrain, grain)
	slots := healthmodels.AlignedSlots(from, to, bucket*metricWindowSlots)
	read, _, err := healthmodels.ReadSettledRuns(ctx, s.settled, base, slots, now.Add(-metricSettle), 1, metricMaxRun,
		func(ctx context.Context, run []healthmodels.Slot) ([]metricPoints, bool, error) {
			p, err := s.metricWindow(ctx, mc, q, aggName, grain, run[0].Start, minTime(run[len(run)-1].End, now))
			if err != nil {
				return nil, false, err
			}
			// A bucket belongs to the window it starts in
			out := make([]metricPoints, len(run))
			for i, t := range p.Times {
				for j, sl := range run {
					if !t.Before(sl.Start) && t.Before(sl.End) {
						out[j].Times = append(out[j].Times, t)
						out[j].Values = append(out[j].Values, p.Values[i])
						break
					}
				}
			}
			return out, true, nil
		})
	if err != nil {
		return healthmodels.SignalSeries{}, err
	}
	var out healthmodels.SignalSeries
	for _, w := range read {
		for i, t := range w.Times {
			if t.Before(from) || t.After(to) {
				continue
			}
			out.Times = append(out.Times, t)
			out.Values = append(out.Values, w.Values[i]*scale)
		}
	}
	out.Per = bucketNote(window, bucket, agg.countLike)
	return out, nil
}

// metricWindow reads the buckets in [start, end) from the metrics API, combined across the dimension filter's series.
func (s *Service) metricWindow(ctx context.Context, mc *armmonitor.MetricsClient, q SignalQuery, aggName, grain string, start, end time.Time) (metricPoints, error) {
	agg := metricAggs[aggName]
	// An average over several series (a dimension filter) is the sum of their totals over the sum of their counts, so
	// ask for those with it; a signal with no filter has one series and asks for its own aggregation alone. A
	// metric that refuses the combined request (400) is asked again for its own.
	requests := []string{agg.own}
	if aggName == "average" && strings.TrimSpace(q.DimensionFilter) != "" {
		requests = []string{"Average,Total,Count", agg.own}
	}
	opts := &armmonitor.MetricsClientListOptions{
		Metricnames: &q.Metric,
		Timespan:    ptr(start.UTC().Format(time.RFC3339) + "/" + end.UTC().Format(time.RFC3339)),
		Interval:    &grain,
	}
	if q.Namespace != "" {
		opts.Metricnamespace = &q.Namespace
	}
	if f := strings.TrimSpace(q.DimensionFilter); f != "" {
		opts.Filter = &f
	}
	var res armmonitor.MetricsClientListResponse
	var err error
	for i, r := range requests {
		opts.Aggregation = &r
		res, err = mc.List(ctx, q.ResourceID, opts)
		var respErr *azcore.ResponseError
		if err != nil && i < len(requests)-1 && errors.As(err, &respErr) && respErr.StatusCode == http.StatusBadRequest {
			continue
		}
		break
	}
	if err != nil {
		return metricPoints{}, azure.SDKError(err)
	}
	for _, m := range res.Value {
		if m == nil || len(m.Timeseries) == 0 {
			continue
		}
		times, values, err := combineSeries(m.Timeseries, aggName)
		return metricPoints{Times: times, Values: values}, err
	}
	return metricPoints{}, nil
}

// combineSeries is the exact aggregate of the series a dimension filter matched, per bucket, oldest first: Total and
// Count are summed, Minimum is the smallest minimum, Maximum the largest maximum, and Average is the sum of the
// totals over the sum of the counts (a bucket with one series has its own average). errNoExact when the metric gave
// no totals and counts for a bucket of several series.
func combineSeries(series []*armmonitor.TimeSeriesElement, agg string) ([]time.Time, []float64, error) {
	type acc struct {
		v, total, count float64
		n, nTC          int
		avg             float64
	}
	buckets := map[time.Time]*acc{}
	for _, ts := range series {
		if ts == nil {
			continue
		}
		for _, d := range ts.Data {
			if d == nil || d.TimeStamp == nil {
				continue
			}
			var v *float64
			switch agg {
			case "total":
				v = d.Total
			case "count":
				v = d.Count
			case "minimum":
				v = d.Minimum
			case "maximum":
				v = d.Maximum
			default:
				v = d.Average
			}
			if v == nil {
				continue
			}
			a := buckets[*d.TimeStamp]
			if a == nil {
				a = &acc{}
				buckets[*d.TimeStamp] = a
			}
			switch {
			case a.n == 0:
				a.v = *v
			case agg == "minimum":
				a.v = min(a.v, *v)
			case agg == "maximum":
				a.v = max(a.v, *v)
			case agg == "total" || agg == "count":
				a.v += *v
			}
			a.n++
			a.avg = *v
			if d.Total != nil && d.Count != nil {
				a.total += *d.Total
				a.count += *d.Count
				a.nTC++
			}
		}
	}
	times := make([]time.Time, 0, len(buckets))
	for t := range buckets {
		times = append(times, t)
	}
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	values := make([]float64, 0, len(times))
	for _, t := range times {
		a := buckets[t]
		switch {
		case agg != "average" || a.n == 1:
			if agg == "average" {
				a.v = a.avg
			}
			values = append(values, a.v)
		case a.nTC == a.n && a.count > 0:
			values = append(values, a.total/a.count)
		default:
			return nil, nil, errNoExact
		}
	}
	return times, values, nil
}
