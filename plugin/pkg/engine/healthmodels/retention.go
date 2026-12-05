package healthmodels

import "time"

// Retainer is a source that keeps its health history only so long (Azure: 30 days). Without it, or with 0, a
// source keeps everything it has recorded.
type Retainer interface {
	// Retention is how far back history can be requested, 0 for no limit.
	Retention() time.Duration
}

// AlertLookback is how far back the datasource looks for what is open or firing now (alerts, the state change
// behind an alert): 30 days, or the source's retention when that is shorter. The timelines don't use it: they follow
// the range asked for, within the source's retention.
const AlertLookback = 30 * 24 * time.Hour

// historyCutTolerance: a range that starts less than this share of itself (and 1 h) before the cut-off is not
// marked, so "Last 30 days", resolved a moment before the read, has no band.
const historyCutTolerance = 0.01

// RetentionOf is how far back the source's history goes, 0 for no limit or a nil source.
func RetentionOf(src Source) time.Duration {
	if r, ok := src.(Retainer); ok {
		return r.Retention()
	}
	return 0
}

// LookBack is the oldest time to read the source's history from at now for what is open or firing: now minus
// AlertLookback, or minus the source's retention when that is shorter.
func LookBack(src Source, now time.Time) time.Time {
	d := AlertLookback
	if r := RetentionOf(src); r > 0 && r < d {
		d = r
	}
	return now.Add(-d)
}

// RetentionFor is the retention of the source that owns the model ID (0: no limit, or no source).
func (s Sources) RetentionFor(modelID string) time.Duration {
	return RetentionOf(s.owner(modelID))
}

// LookBackFor is LookBack for the source that owns the model ID.
func (s Sources) LookBackFor(modelID string, now time.Time) time.Time {
	return LookBack(s.owner(modelID), now)
}

// HistoryFrom is the oldest time the model's history has data for when the range [from, to] starts before it, with
// ok true: the source's retention at now. ok is false when from is within it (or not by more than 1% of the range
// and an hour), or the source has no limit.
func (s Sources) HistoryFrom(modelID string, from, to, now time.Time) (cut time.Time, ok bool) {
	r := s.RetentionFor(modelID)
	if r <= 0 {
		return time.Time{}, false
	}
	cut = now.Add(-r)
	gap := cut.Sub(from)
	return cut, gap > time.Hour && float64(gap) > historyCutTolerance*float64(to.Sub(from))
}
