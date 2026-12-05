package azurehm

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// The alerts of every model a page, a tab or a panel asks for come from one Resource Graph read: the alerts of all the
// health models the identity can read since the start of what the widest recent asker needs, fired and resolved. A
// model's alerts are that list filtered to the model, its entity and the range, so the number of requests doesn't grow
// with the number of models or of views.
//
//   - One entry per Service (sharedAlerts), replaced when it is read again: it holds one list whatever the number of
//     reads, ranges and hours. At most one read runs: an asker who needs a longer range than the running read has
//     records it (wanted) and waits; the next read, when this one ends, is for the wanted range.
//   - It is read on a context of its own (sharedLoadBudget), not on a page's: a page waits for it up to two thirds of its
//     own time, and a read that outlasts a page is still there for the next. A read that runs out of its budget, or fails,
//     is remembered for a while (sharedSlowFor, alertTTL), so the next asker gets the last good list or the error at once.
//   - What a page that can't wait or can't read gets: the last good list (staleAlertsFor) with its age, else the error.
//     A page of one model that only found the read busy asks for its own model's alerts through the model's cached read
//     (alertRead: the 15 s reuse, its error and the stale list); a page of many models never does, so it can't make a read
//     per model.
//   - It reaches back as far as the widest asker of the last five minutes (a longer range grows it, a shorter one doesn't
//     shrink it for that long) and every read is kept, because it starts at that reach; what is firing now is not read through it (the Firing view's firing-only read is
//     FiredAlerts', which takes only the fired alerts).
//   - A list that ran past the pages one read follows is the newest alerts and says so (StaleRead.Cut, a Diagnostics line).
//
// An alert rule's read keeps asking Azure for what it needs (Alerts for a rule goes to ForTarget; FiredAlerts is its one
// query of all models).

// sharedLoadBudget is how long the shared read may run, whoever asked for it (a variable for tests).
var sharedLoadBudget = 60 * time.Second

const (
	// sharedSlowFor is how long a read that ran out of its budget is remembered as a failure.
	sharedSlowFor = 30 * time.Second
	// sharedReach is how long the widest range asked keeps the read that wide.
	sharedReach = 5 * time.Minute
)

// errSharedBusy is the shared read that a page couldn't wait for: Azure's slowness, as the one a page of one model can
// ask around.
var errSharedBusy error = azure.Remote(errors.New("the alerts of all models are still being read"))

// errSharedSlow is the shared read that ran out of its budget.
var errSharedSlow error = azure.Remote(errors.New("Azure's alerts of all models could not be read in time"))

// sharedAlerts is the shared read: its last good list, the read under way, and the last failure.
type sharedAlerts struct {
	mu sync.Mutex
	// the last good read: its list, how far back it reaches, when it was read and how many alerts it is cut to (0: whole)
	have bool
	list []healthmodels.Alert
	from time.Time
	at   time.Time
	cut  int
	// failed is the last read's failure, kept until failedUntil so a source that can't be reached is asked once
	failed      error
	failedUntil time.Time
	// reach is the widest from asked in the last sharedReach, and when it was asked
	reach   time.Time
	reachAt time.Time
	// cur is the read under way (one at most); wanted is the widest from an asker needed that cur doesn't reach (zero: none)
	cur    *sharedLoad
	wanted time.Time
	// waits counts the times an asker began to wait for a read (for tests to know it has)
	waits int
}

type sharedLoad struct {
	from time.Time
	done chan struct{}
}

func (sa *sharedAlerts) reset() {
	sa.mu.Lock()
	sa.have, sa.list, sa.failed = false, nil, nil
	sa.mu.Unlock()
}

// waiting is how many times askers began to wait for a read (for tests).
func (sa *sharedAlerts) waiting() int {
	sa.mu.Lock()
	defer sa.mu.Unlock()
	return sa.waits
}

// size is how many alerts the entry holds (for tests).
func (sa *sharedAlerts) size() int {
	sa.mu.Lock()
	defer sa.mu.Unlock()
	return len(sa.list)
}

// earlier is the earlier of two times, the zero time being none.
func earlier(a, b time.Time) time.Time {
	if a.IsZero() || (!b.IsZero() && b.Before(a)) {
		return b
	}
	return a
}

// loadAll is the read of every model's alerts since from (readAll, when a test sets it).
func (s *Service) loadAll(ctx context.Context, from time.Time) ([]healthmodels.Alert, bool, error) {
	if s.readAll != nil {
		return s.readAll(ctx, from)
	}
	raw, cut, err := s.alerts.Since(ctx, healthModelService, from)
	if err != nil {
		return nil, false, err
	}
	list, _ := alertsFrom(raw, nil)
	r, _ := s.refs(ctx)
	return r.attach(list), cut, nil
}

// sinceAll is the alerts of every model since from.
func (s *Service) sinceAll(ctx context.Context, from time.Time) ([]healthmodels.Alert, error) {
	from = from.Truncate(time.Minute)
	sa := &s.shared
	var wait <-chan time.Time
	for range 4 {
		now := s.now()
		sa.mu.Lock()
		if sa.reachAt.IsZero() || now.Sub(sa.reachAt) > sharedReach || from.Before(sa.reach) {
			sa.reach, sa.reachAt = from, now
		}
		if sa.have && !sa.from.After(from) && now.Sub(sa.at) < alertTTL {
			list, cut := sa.list, sa.cut
			sa.mu.Unlock()
			noteCut(ctx, cut, len(list))
			return slices.Clone(list), nil
		}
		if sa.failed != nil && now.Before(sa.failedUntil) {
			err := sa.failed
			sa.mu.Unlock()
			return s.sharedStale(ctx, from, err)
		}
		cur := sa.cur
		if cur == nil {
			cur = &sharedLoad{from: earlier(earlier(from, sa.reach), sa.wanted), done: make(chan struct{})}
			sa.cur, sa.wanted = cur, time.Time{}
			go s.runShared(cur)
		} else if cur.from.After(from) {
			sa.wanted = earlier(sa.wanted, from)
		}
		sa.waits++
		sa.mu.Unlock()
		if wait == nil {
			if dl, ok := ctx.Deadline(); ok {
				t := time.NewTimer(time.Until(dl) * 2 / 3)
				defer t.Stop()
				wait = t.C
			}
		}
		select {
		case <-cur.done:
		case <-wait:
			return s.sharedStale(ctx, from, errSharedBusy)
		case <-ctx.Done():
			return s.sharedStale(ctx, from, errSharedBusy)
		}
	}
	return s.sharedStale(ctx, from, errSharedBusy)
}

// readShared reads the alerts of every model on a context of its own, whatever happens in the read: a panic is a failure.
func (s *Service) readShared(from time.Time) (list []healthmodels.Alert, cut, slow bool, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), sharedLoadBudget)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			// no value of the panic: it can carry a resource's name
			slog.Error("The read of every model's alerts stopped unexpectedly")
			list, cut, slow, err = nil, false, false, errors.New("the alerts could not be read")
		}
	}()
	if s.unreachable() {
		return nil, false, false, errUnreachable
	}
	list, cut, err = s.loadAll(ctx, from)
	// A read that ran out of its budget waiting for the sign-in is the sign-in's failure, with its reason, not Azure's slowness
	return list, cut, err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) && !azure.IsSignInError(err), err
}

// runShared is the one read under way: it keeps its answer and ends it, whatever the answer.
func (s *Service) runShared(cur *sharedLoad) {
	list, cut, slow, err := s.readShared(cur.from)
	now := s.now()
	sa := &s.shared
	sa.mu.Lock()
	defer func() {
		// only the read that is the current one ends it
		if sa.cur == cur {
			sa.cur = nil
		}
		sa.mu.Unlock()
		close(cur.done)
	}()
	switch {
	case err == nil:
		// every read starts at the widest recent ask (earlier(from, reach, wanted)), so the newest one is kept
		sa.have, sa.list, sa.from, sa.at, sa.cut = true, list, cur.from, now, 0
		if cut {
			sa.cut = len(list)
		}
		sa.failed = nil
	case slow:
		sa.failed, sa.failedUntil = errSharedSlow, now.Add(sharedSlowFor)
	case errors.Is(err, context.Canceled):
		// nobody's failure: the next asker reads again
	case isGateThrottle(err):
		// the gate's own answer: kept until its wait ends, so askers don't start reads it refuses
		sa.failed, sa.failedUntil = err, now.Add(gateThrottleHold)
	case !callerLimited(err):
		sa.failed, sa.failedUntil = err, now.Add(alertTTL)
	}
}

// sharedStale answers a page that can't have the shared read: the last good list, up to staleAlertsFor old and reaching
// back as far as asked, with its age noted; else err.
func (s *Service) sharedStale(ctx context.Context, from time.Time, err error) ([]healthmodels.Alert, error) {
	sa := &s.shared
	now := s.now()
	sa.mu.Lock()
	defer sa.mu.Unlock()
	if staleOK(err) && sa.have && now.Sub(sa.at) <= staleAlertsFor && !sa.from.After(from) {
		var armErr *azure.Error
		throttled := errors.As(err, &armErr) && armErr.Status == http.StatusTooManyRequests
		healthmodels.NoteStale(ctx, healthmodels.StaleRead{Age: now.Sub(sa.at), Throttled: throttled})
		noteCut(ctx, sa.cut, len(sa.list))
		return slices.Clone(sa.list), nil
	}
	return nil, err
}

func noteCut(ctx context.Context, cut, n int) {
	if cut > 0 {
		healthmodels.NoteStale(ctx, healthmodels.StaleRead{Cut: n})
	}
}

// modelAlerts is the alerts of the model (and of its entity, when set) that fired in [from, to], out of the list of
// every model's, newest first as it was read.
func modelAlerts(all []healthmodels.Alert, modelID, entityName string, from, to time.Time) []healthmodels.Alert {
	var out []healthmodels.Alert
	for _, a := range all {
		if strings.EqualFold(a.ModelID, modelID) && (entityName == "" || a.EntityName == entityName) &&
			!a.Fired.Before(from) && !a.Fired.After(to) {
			out = append(out, a)
		}
	}
	return out
}

// pageAlerts is a model's alerts of a page read: firing-only reads (the Firing view) come from the fired alerts' read,
// the others from the shared read. A page of one model that found the shared read busy asks for the model's own alerts
// through the model's cached read; any other failure of the shared read is the page's answer (the last good list, or the
// error once), and a page of many models never asks per model.
func (s *Service) pageAlerts(ctx context.Context, modelID, entityName string, from, to time.Time) ([]healthmodels.Alert, error) {
	if healthmodels.IsFiringOnly(ctx) {
		fired, err := s.FiredAlerts(ctx, from)
		if err != nil {
			return nil, err
		}
		return modelAlerts(fired, modelID, entityName, from, to), nil
	}
	all, err := s.sinceAll(ctx, from)
	if err == nil {
		return modelAlerts(all, modelID, entityName, from, to), nil
	}
	if !errors.Is(err, errSharedBusy) || healthmodels.IsMultiModelRead(ctx) || ctx.Err() != nil {
		return nil, err
	}
	ask := alertAsk{key: fmt.Sprintf("model\x00%s\x00%s\x00%d\x00%d", modelID, entityName, from.Unix()/60, to.Unix()/60),
		scope: scopeOfModel(modelID, entityName), from: from,
		keep: func(a healthmodels.Alert) bool { return !a.Fired.Before(from) && !a.Fired.After(to) }}
	return s.alertRead(ctx, ask, func() ([]healthmodels.Alert, error) {
		list, err := alertsFrom(s.alerts.ForTarget(ctx, modelID, entityName, from, to))
		return s.forModel(ctx, modelID, list, err)
	})
}

// gateThrottleHold is how long the gate's own throttle answer is kept as the shared read's failure.
const gateThrottleHold = 5 * time.Second

// isGateThrottle says whether err is the Resource Graph gate's answer to a wait it won't make (azure.ThrottledByQuota).
func isGateThrottle(err error) bool {
	var armErr *azure.Error
	return errors.As(err, &armErr) && armErr.Code == azure.ThrottledByQuota
}
