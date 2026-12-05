package states

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// StateTimes is how long an entity spent in each health state.
type StateTimes map[string]time.Duration

// Interval is a stretch of time [From, To).
type Interval struct{ From, To time.Time }

// Merged is the intervals clipped to [from, to], sorted, with the empty ones dropped and the overlapping ones joined.
func Merged(from, to time.Time, in []Interval) []Interval { return merged(from, to, in) }

// merged is the intervals clipped to [from, to], sorted, with the empty ones dropped and the overlapping ones joined.
func merged(from, to time.Time, in []Interval) []Interval {
	var out []Interval
	for _, iv := range in {
		if iv.From.Before(from) {
			iv.From = from
		}
		if iv.To.After(to) {
			iv.To = to
		}
		if iv.To.After(iv.From) {
			out = append(out, iv)
		}
	}
	slices.SortFunc(out, func(a, b Interval) int { return a.From.Compare(b.From) })
	joined := out[:0]
	for _, iv := range out {
		if n := len(joined); n > 0 && !iv.From.After(joined[n-1].To) {
			if iv.To.After(joined[n-1].To) {
				joined[n-1].To = iv.To
			}
			continue
		}
		joined = append(joined, iv)
	}
	return joined
}

// LeftOut is how much of [from, to] the intervals cover (overlaps counted once).
func LeftOut(from, to time.Time, excluded []Interval) time.Duration {
	var d time.Duration
	for _, iv := range merged(from, to, excluded) {
		d += iv.To.Sub(iv.From)
	}
	return d
}

// StateDurations adds up the time in each state over [from, to]: start until the first transition, then each
// transition's new state until the next one, the last until to. The excluded intervals (a maintenance window left out of
// the health objective) count for no state.
func StateDurations(from, to time.Time, start string, transitions []healthmodels.Transition, excluded []Interval) StateTimes {
	st := StateTimes{}
	skip := merged(from, to, excluded)
	add := func(state string, a, b time.Time) {
		d := b.Sub(a)
		for _, iv := range skip {
			if lo, hi := laterOf(a, iv.From), earlierOf(b, iv.To); hi.After(lo) {
				d -= hi.Sub(lo)
			}
		}
		if d > 0 {
			st[state] += d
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
	if to.After(at) {
		add(cur, at, to)
	}
	return st
}

func laterOf(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlierOf(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// Achieved is the percentage of time the entity wasn't Unhealthy, out of the time its state was known, as a
// health objective measures it: Unhealthy counts as downtime, Degraded doesn't (Microsoft's health states
// table). Rounded down to two decimals, so it never shows 100 for an entity that was ever Unhealthy. Unknown
// time (no data) counts neither way; false when nothing was known.
func (st StateTimes) Achieved() (float64, bool) {
	var known time.Duration
	for state, d := range st {
		if state != "Unknown" {
			known += d
		}
	}
	if known == 0 {
		return 0, false
	}
	return math.Floor(10000*float64(known-st["Unhealthy"])/float64(known)) / 100, true
}
