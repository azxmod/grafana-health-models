package states

import (
	"fmt"
	"sort"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Aggregation combines the values inside a downsampling bucket.
type Aggregation string

const (
	AggAvg  Aggregation = "avg"
	AggMin  Aggregation = "min"
	AggMax  Aggregation = "max"
	AggLast Aggregation = "last"
)

func ParseAggregation(s string) (Aggregation, error) {
	switch Aggregation(s) {
	case "":
		return AggAvg, nil
	case AggAvg, AggMin, AggMax, AggLast:
		return Aggregation(s), nil
	}
	return "", fmt.Errorf("unknown aggregation %q", s)
}

// BucketSize picks the downsampling bucket: at least interval, and wide enough that the range
// yields at most maxPoints buckets. Zero means no downsampling is needed.
func BucketSize(from, to time.Time, interval time.Duration, maxPoints int64, count int) time.Duration {
	if maxPoints <= 0 || int64(count) <= maxPoints {
		return 0
	}
	bucket := to.Sub(from) / time.Duration(maxPoints)
	if interval > bucket {
		bucket = interval
	}
	if bucket < time.Second {
		bucket = time.Second
	}
	return bucket.Round(time.Second)
}

// Downsample groups points (oldest first) into buckets aligned to bucket multiples since the
// epoch. Each bucket gets the aggregated value and the worst health state seen in it.
func Downsample(points []healthmodels.SignalPoint, bucket time.Duration, agg Aggregation) []healthmodels.SignalPoint {
	if bucket <= 0 || len(points) == 0 {
		return points
	}
	var out []healthmodels.SignalPoint
	var cur healthmodels.SignalPoint
	var sum float64
	var n int
	flush := func() {
		if n > 0 && agg == AggAvg {
			v := sum / float64(n)
			cur.Value = &v
		}
		out = append(out, cur)
	}
	for i, p := range points {
		start := p.OccurredAt.Truncate(bucket)
		if i == 0 || !start.Equal(cur.OccurredAt) {
			if i > 0 {
				flush()
			}
			cur, sum, n = healthmodels.SignalPoint{OccurredAt: start, HealthState: p.HealthState}, 0, 0
		} else if stateSeverity(p.HealthState) > stateSeverity(cur.HealthState) {
			cur.HealthState = p.HealthState
		}
		if p.Value == nil {
			continue
		}
		v := *p.Value
		switch {
		case agg == AggAvg:
			sum += v
		case cur.Value == nil, agg == AggLast,
			agg == AggMin && v < *cur.Value,
			agg == AggMax && v > *cur.Value:
			cur.Value = &v
		}
		n++
	}
	flush()
	return out
}

// WorstOf combines several state series (each oldest first) into one: at every change in any series,
// the worst state that the series hold at that moment. A series counts from its first point on, and
// Unknown ranks below every known state. Consecutive equal states are merged.
func WorstOf(series [][]healthmodels.SignalPoint) []healthmodels.SignalPoint {
	return combine(series, false)
}

// BestOf is like WorstOf with the best known state; Unknown only when no series has a known state.
func BestOf(series [][]healthmodels.SignalPoint) []healthmodels.SignalPoint {
	return combine(series, true)
}

func combine(series [][]healthmodels.SignalPoint, best bool) []healthmodels.SignalPoint {
	var times []time.Time
	for _, s := range series {
		for _, p := range s {
			times = append(times, p.OccurredAt)
		}
	}
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	idx := make([]int, len(series))
	var out []healthmodels.SignalPoint
	for i, t := range times {
		if i > 0 && t.Equal(times[i-1]) {
			continue
		}
		state := "Unknown"
		for si, s := range series {
			for idx[si] < len(s) && !s[idx[si]].OccurredAt.After(t) {
				idx[si]++
			}
			if idx[si] == 0 {
				continue
			}
			cur := s[idx[si]-1].HealthState
			switch sev := stateSeverity(cur); {
			case sev == 0:
			case state == "Unknown", best && sev < stateSeverity(state), !best && sev > stateSeverity(state):
				state = cur
			}
		}
		if len(out) == 0 || out[len(out)-1].HealthState != state {
			out = append(out, healthmodels.SignalPoint{OccurredAt: t, HealthState: state})
		}
	}
	return out
}

// stateSeverity orders health states for "worst of" aggregation. Unknown ranks lowest, as in
// the health model's own WorstOf roll-up.
func stateSeverity(s string) int {
	switch s {
	case "Healthy":
		return 1
	case "Degraded":
		return 2
	case "Unhealthy":
		return 3
	default:
		return 0
	}
}
