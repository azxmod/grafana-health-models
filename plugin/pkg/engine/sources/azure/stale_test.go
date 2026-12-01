package azurehm

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// A page read that can't reach Azure answers with the alerts last read, for five minutes, though a relative range is a
// new cache key every minute; older, or reaching back further than the read did, it is the error.
func TestPageReadServesTheLastAlertsWhenAzureFails(t *testing.T) {
	s, f, now := outageService(t)
	ctx := context.Background()
	rel := func() time.Time { return now.Add(-30 * 24 * time.Hour) }
	if got, err := s.FiredAlerts(ctx, rel()); err != nil || len(got) != 1 {
		t.Fatalf("first read: %v, %v", got, err)
	}
	f.down.Store(true)
	for minute := 1; minute <= 3; minute++ {
		*now = now.Add(time.Minute)
		got, err := s.FiredAlerts(ctx, rel())
		if err != nil || len(got) != 1 || got[0].ID != "alert-1" {
			t.Fatalf("minute %d of the outage: %v, %v; want the last alerts", minute, got, err)
		}
	}
	// a shorter range is answered from the same read, filtered to it (the alert fired two hours before "now")
	if got, err := s.FiredAlerts(ctx, now.Add(-time.Hour)); err != nil || len(got) != 0 {
		t.Errorf("an hour's range: %v, %v; want none of the older alerts", got, err)
	}
	// a range reaching back further than the read did can't be answered from it
	if _, err := s.FiredAlerts(ctx, now.Add(-90*24*time.Hour)); err == nil {
		t.Error("a longer range was answered from a shorter read")
	}
	*now = now.Add(3 * time.Minute)
	if _, err := s.FiredAlerts(ctx, rel()); err == nil {
		t.Error("alerts older than staleAlertsFor were shown")
	}
}

// While the breaker is open a page read with nothing to show fails at once.
func TestPageReadWithNothingReadFailsAtOnceWhileOpen(t *testing.T) {
	s, f, now := outageService(t)
	f.down.Store(true)
	for i := range 3 {
		if _, err := s.FiredAlerts(context.Background(), since.Add(time.Duration(i)*time.Hour)); err == nil {
			t.Fatal("no error")
		}
	}
	before := f.requests.Load()
	*now = now.Add(alertTTL + time.Second)
	if _, err := s.FiredAlerts(context.Background(), since.Add(48*time.Hour)); !errors.Is(err, errUnreachable) || f.requests.Load() != before {
		t.Errorf("page read while open: %v after %d requests", err, f.requests.Load()-before)
	}
}

// The last good read survives the entries' wipe, and Acknowledge drops the acknowledged model's.
func TestLastGoodAlertsSurviveTheWipeAndAcknowledgeDropsTheModels(t *testing.T) {
	var c alertCache
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	keep := func(healthmodels.Alert) bool { return true }
	c.remember(scopeFired, now, alertOf("a"), now)
	c.remember(scopeOfModel("/Subscriptions/X/m1", ""), now, alertOf("b"), now)
	c.remember(scopeOfModel("/subscriptions/x/m2", "web"), now, alertOf("c"), now)
	for i := range alertCacheMax + 5 { // the entries are wiped at their maximum
		_, _ = c.read(fmt.Sprint("k", i), now, func() ([]healthmodels.Alert, error) { return nil, nil })
	}
	if _, _, ok := c.recall(scopeFired, now, now, keep); !ok {
		t.Fatal("the last good read was lost with the entries")
	}
	c.forgetGood("/subscriptions/x/m1")
	if _, _, ok := c.recall(scopeFired, now, now, keep); ok {
		t.Error("the all-models read kept the old state after Acknowledge")
	}
	if _, _, ok := c.recall(scopeOfModel("/subscriptions/x/m1", ""), now, now, keep); ok {
		t.Error("the model's read kept the old state after Acknowledge")
	}
	if _, _, ok := c.recall(scopeOfModel("/subscriptions/x/m2", "web"), now, now, keep); !ok {
		t.Error("another model's read was dropped")
	}
}
