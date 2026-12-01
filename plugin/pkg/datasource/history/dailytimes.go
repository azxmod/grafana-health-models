package history

import (
	"cmp"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
)

// dayTimes is how long an entity spent in each state on one day, and how long maintenance covered it.
type dayTimes struct {
	Start, End  time.Time
	States      states.StateTimes
	Maintenance time.Duration
}

// worst is the day's state for its cell: Unhealthy, else Degraded, else Healthy, else Unknown (a day with no known
// time, or one that maintenance left out of the objective entirely).
func (d dayTimes) worst() string {
	for _, s := range []string{"Unhealthy", "Degraded", "Healthy"} {
		if d.States[s] > 0 {
			return s
		}
	}
	return "Unknown"
}

// dayBounds are the days that [from, to] touches in loc, each from one local midnight to the next (23 or 25 hours
// across a clock change). The first and the last are whole days: the time counted in them stops at the range's ends,
// so they are partial.
func dayBounds(from, to time.Time, loc *time.Location) []dayTimes {
	var days []dayTimes
	f := from.In(loc)
	start := time.Date(f.Year(), f.Month(), f.Day(), 0, 0, 0, 0, loc)
	for start.Before(to) {
		next := time.Date(start.Year(), start.Month(), start.Day()+1, 0, 0, 0, 0, loc)
		days = append(days, dayTimes{Start: start, End: next, States: states.StateTimes{}})
		start = next
	}
	return days
}

// dailyTimes adds up, for each day of [from, to], the time in each state (StateDurations' rules: Unknown before the
// first record, the intervals in excluded count for no state) and the time the maintenance intervals cover. One
// pass over the transitions, the days and the intervals: the work grows with their number, not with their product.
func dailyTimes(from, to time.Time, loc *time.Location, start string, transitions []healthmodels.Transition, excluded, maintenance []states.Interval) []dayTimes {
	days := dayBounds(from, to, loc)
	skip := states.Merged(from, to, excluded)
	di, sj := 0, 0
	add := func(state string, a, b time.Time) {
		for a.Before(b) {
			for di < len(days)-1 && !a.Before(days[di].End) {
				di++
			}
			e := b
			if days[di].End.Before(e) {
				e = days[di].End
			}
			d := e.Sub(a)
			for sj < len(skip) && !skip[sj].To.After(a) {
				sj++
			}
			for k := sj; k < len(skip) && skip[k].From.Before(e); k++ {
				if o := earlier(e, skip[k].To).Sub(later(a, skip[k].From)); o > 0 {
					d -= o
				}
			}
			if d > 0 {
				days[di].States[state] += d
			}
			a = e
		}
	}
	cur, at := cmp.Or(start, "Unknown"), from
	for _, t := range transitions {
		if t.OccurredAt.After(at) && !t.OccurredAt.After(to) {
			add(cur, at, t.OccurredAt)
			at = t.OccurredAt
		}
		cur = cmp.Or(t.NewState, "Unknown")
	}
	add(cur, at, to)

	di = 0
	for _, iv := range states.Merged(from, to, maintenance) {
		a := iv.From
		for a.Before(iv.To) {
			for di < len(days)-1 && !a.Before(days[di].End) {
				di++
			}
			e := earlier(iv.To, days[di].End)
			days[di].Maintenance += e.Sub(a)
			a = e
		}
	}
	return days
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
