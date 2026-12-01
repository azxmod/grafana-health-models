package azurehm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// A Log Analytics signal's chart is a replay: the signal's unchanged query runs once per chart point, with
// `set query_now = datetime(<point>);` in front. `query_now` overrides now() (Learn:
// https://learn.microsoft.com/kusto/query/set-statement and https://learn.microsoft.com/kusto/api/rest/request-properties),
// so a query that uses ago() sees the point's time. A signal with a time grain is evaluated over that window, so the
// request's timespan is the window ending at the point; one without ("If not specified, the KQL query must define a
// time range", the SDK's TimeGrain) is sent with no timespan, and 5 min is only the step between points. Each point is
// what the health model would have evaluated then.
//
// At most maxReplayPoints points per chart, aligned to the signal's window and the epoch. Log Analytics throttles per
// user, and the datasource is one user for every viewer and panel: 5 concurrent queries, 200 queued, 200 requests per
// 30 s (Learn: https://learn.microsoft.com/azure/azure-monitor/service-limits, "Log Analytics workspace limits", user
// query throttling). So one semaphore on the Service (replayConcurrency running) covers all replays, and singleflight
// makes a point two panels or viewers ask for at once one request; azure.QueryLogs retries a 429 after its Retry-After.
// A point older than replaySettle is kept in the plugin's settled store (healthmodels.ReadSettled), once the whole replay has read. A point that fails for a transient reason or has no value is
// a gap (NaN); a permanent failure (a 4xx other than 429: a missing role, a query that doesn't parse) stops the replay,
// is remembered for replayFailureTTL per (workspace, query), and makes the chart use the recorded values.

const (
	maxReplayPoints   = 48
	replayConcurrency = 4
	// replaySettle is how old a point must be to be kept in the settled store: logs arrive late, so a recent point can still change.
	replaySettle = 15 * time.Minute
	// replayEmptySettle is how old a point must be for an answer with no value to be kept: an ingestion delay can make a
	// point empty for hours.
	replayEmptySettle = 6 * time.Hour
	replayFailureTTL  = 5 * time.Minute
	replayTimeout     = 2 * time.Minute
)

// replayStore remembers the queries that failed for good (a point's value is kept in the plugin's settled store).
type replayStore struct {
	failed ttlCache[error]
}

// failure is the permanent error a query had lately, or nil.
func (c *replayStore) failure(key string, now time.Time) error {
	err, _ := c.failed.get(key, now)
	return err
}

func (c *replayStore) fail(key string, err error, now time.Time) {
	c.failed.put(key, err, now, replayFailureTTL)
}

// replayKey hashes what a point's value depends on, so the cache doesn't hold query texts.
func replayKey(parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(h[:])
}

// permanentFailure says a query will fail the same way again: a 4xx other than 429 (and 408).
func permanentFailure(err error) bool {
	var ae *azure.Error
	return errors.As(err, &ae) && ae.Status >= 400 && ae.Status < 500 && ae.Status != http.StatusTooManyRequests && ae.Status != http.StatusRequestTimeout
}

// replayPoints are the chart's points in [from, to]: multiples of a step that is a multiple of the signal's window,
// large enough for at most maxReplayPoints.
func replayPoints(from, to time.Time, window time.Duration) []time.Time {
	step := window
	if span := to.Sub(from); span/step > maxReplayPoints-1 {
		step = window * time.Duration(math.Ceil(float64(span)/float64(maxReplayPoints-1)/float64(window)))
	}
	var pts []time.Time
	for n := (from.UnixNano() + int64(step) - 1) / int64(step) * int64(step); n <= to.UnixNano(); n += int64(step) {
		pts = append(pts, time.Unix(0, n).UTC())
	}
	return pts
}

func (s *Service) replaySeries(ctx context.Context, base healthmodels.SettledKey, q SignalQuery, from, to time.Time) (healthmodels.SignalSeries, error) {
	if !s.client.HasLogs() {
		return healthmodels.SignalSeries{}, errNoLiveData("the datasource's sign-in can't get a Log Analytics token")
	}
	now := s.now()
	grain := parseISODuration(q.TimeGrain)
	window := cmpDuration(grain, defaultLogsWindow)
	failKey := replayKey(q.WorkspaceID, q.Query, q.TimeGrain)
	if err := s.replays.failure(failKey, now); err != nil {
		return healthmodels.SignalSeries{}, err
	}
	pts := replayPoints(from, minTime(to, now), window)
	if len(pts) == 0 {
		return healthmodels.SignalSeries{}, errNoLiveData("the range has no point to replay")
	}
	slots := make([]healthmodels.Slot, len(pts))
	for i, at := range pts {
		slots[i] = healthmodels.Slot{Start: at, End: at.Add(time.Microsecond)}
	}
	// A point is what the signal's query gave at that time: the series is the query, its workspace, value column and window
	base.Kind, base.Version = healthmodels.SettledReplay, replayKey(q.WorkspaceID, q.ValueColumn, q.Query, q.TimeGrain)
	read, _, err := healthmodels.ReadSettled(ctx, s.settled, base, slots, now.Add(-replaySettle+time.Microsecond), replayConcurrency,
		func(ctx context.Context, sl healthmodels.Slot) (*float64, bool, error) {
			if ctx.Err() != nil { // another point failed for good
				return nil, false, ctx.Err()
			}
			v, err := s.replayPoint(ctx, q, sl.Start, window, grain > 0)
			switch {
			case err == nil:
				// An empty answer near now may be an ingestion delay: it is kept only once well settled
				return v, v != nil || !sl.Start.After(now.Add(-replayEmptySettle)), nil
			case ctx.Err() != nil:
				return nil, false, ctx.Err()
			case permanentFailure(err):
				s.replays.fail(failKey, err, s.now()) // when it happened
				return nil, false, err
			}
			return nil, false, nil // a gap, not stored: the next read asks again
		})
	if err != nil {
		return healthmodels.SignalSeries{}, err
	}
	values := make([]float64, len(pts))
	for i, v := range read {
		values[i] = math.NaN()
		if v != nil {
			values[i] = *v
		}
	}
	out := healthmodels.SignalSeries{Times: pts, Values: values}
	for _, v := range values {
		if !math.IsNaN(v) {
			return out, nil
		}
	}
	return healthmodels.SignalSeries{}, errors.New("the query returned no value for any point")
}

// replayPoint is the value of one point (it returns only when its request has ended, so a replay leaves nothing behind): one request (shared by everyone asking for the same point
// at once, and queued behind the other replays). withWindow: the signal has a
// time grain, so the request's timespan is the window ending at the point.
func (s *Service) replayPoint(ctx context.Context, q SignalQuery, at time.Time, window time.Duration, withWindow bool) (*float64, error) {
	key := replayKey(q.WorkspaceID, q.ValueColumn, q.Query, q.TimeGrain, at.UTC().Format(time.RFC3339))
	type result struct{ v *float64 }
	ch := s.flights.DoChan(key, func() (any, error) {
		// The request outlives the caller that started it: others may be waiting for it
		fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), replayTimeout)
		defer cancel()
		if s.replaySem != nil {
			select {
			case s.replaySem <- struct{}{}:
				defer func() { <-s.replaySem }()
			case <-fctx.Done():
				return nil, fctx.Err()
			case <-ctx.Done(): // the replay that started this request stopped before it began
				return nil, ctx.Err()
			}
		}
		var start time.Time // zero: no timespan
		if withWindow {
			start = at.Add(-window)
		}
		table, err := s.client.QueryLogs(fctx, q.WorkspaceID, replayQuery(q.Query, at), start, at)
		if err != nil {
			return nil, err
		}
		return result{logsValue(table, q.ValueColumn)}, nil
	})
	select {
	case r := <-ch:
		if r.Err != nil {
			return nil, r.Err
		}
		return r.Val.(result).v, nil
	case <-ctx.Done():
		// A request on its way finishes (the replay returns only when none of its requests is left); one still
		// queued gives up above.
		<-ch
		return nil, ctx.Err()
	}
}

// replayQuery is the signal's query as it ran at time at: `set query_now`, then the text as it is.
func replayQuery(query string, at time.Time) string {
	return "set query_now = datetime(" + at.UTC().Format("2006-01-02T15:04:05Z") + "); " + query
}

// logsValue is the signal's value in a result, the way the SDK defines it: the first row's value column
// (valueColumn, else the first column). nil, a gap, when there is no row, the cell is null or it isn't a number.
func logsValue(t azure.LogsTable, valueColumn string) *float64 {
	vi := 0
	if valueColumn != "" {
		vi = -1
		for i, c := range t.Columns {
			if c.Name == valueColumn {
				vi = i
				break
			}
		}
	}
	if vi < 0 || len(t.Rows) == 0 || len(t.Rows[0]) <= vi {
		return nil
	}
	var v *float64
	if json.Unmarshal(t.Rows[0][vi], &v) != nil {
		return nil
	}
	return v
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
