package azurehm

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Whether Azure can be reached is the client's breaker (pkg/engine/azure, breaker.go): it opens after several requests
// in a row that couldn't reach Azure, never for one slow read. While it is open the live reads of the next viewers
// (alerts, the history's tail) fail at once instead of each waiting for its own timeout, and the pages answer without
// them. Azure answering with an error (a 403, a 429) is not unreachable.

// errUnreachable is Azure's failure, as the one it stands for: the datasource answers it as a downstream error.
var errUnreachable = azure.ErrUnreachable

func (s *Service) unreachable() bool { return s.client.Unreachable() }

// alertAsk is what an alert read asks for: its cache key (with the minute of its range, for the reuse), its scope
// (without the range, for the last good read), when it reaches back to and which alerts are in its range.
type alertAsk struct {
	key, scope string
	from       time.Time
	keep       func(healthmodels.Alert) bool
}

// alertRead is a read of alerts for a page: reused for alertTTL (a failure too), failing at once while Azure is
// unreachable, and answered with the last alerts read of the scope (up to staleAlertsFor old, filtered to the range
// asked) when Azure is slow, throttled or down. A rule's read (healthmodels.AsRuleRead) decides whether alerts are
// raised or resolved: it goes to Azure each time, whatever was read or failed before, and its failure is an error,
// never an empty list.
func (s *Service) alertRead(ctx context.Context, ask alertAsk, load func() ([]healthmodels.Alert, error)) ([]healthmodels.Alert, error) {
	if healthmodels.IsRuleRead(ctx) {
		return load()
	}
	list, err := s.alertReads.read(ask.key, s.now(), func() ([]healthmodels.Alert, error) {
		s.alertReads.clearStale(ask.key)
		var list []healthmodels.Alert
		err := errUnreachable
		if !s.unreachable() {
			list, err = load()
		}
		now := s.now()
		if err == nil {
			s.alertReads.remember(ask.scope, ask.from, list, now)
		} else if staleOK(err) {
			if old, age, ok := s.alertReads.recall(ask.scope, ask.from, now, ask.keep); ok {
				slog.Warn("Azure's alerts can't be read; showing the last read", "ageSeconds", int(age.Seconds()))
				var armErr *azure.Error
				s.alertReads.markStale(ask.key, healthmodels.StaleRead{Age: age, Throttled: errors.As(err, &armErr) && armErr.Status == http.StatusTooManyRequests})
				return old, nil
			}
		}
		return list, err
	})
	if st, ok := s.alertReads.staleOf(ask.key); ok && err == nil {
		healthmodels.NoteStale(ctx, st)
	}
	return list, err
}
