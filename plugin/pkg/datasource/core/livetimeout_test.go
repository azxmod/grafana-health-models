package core_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// hangingAlerts is a source whose alerts read waits until its context ends (a sign-in that keeps retrying).
type hangingAlerts struct{ dstest.Source }

func (hangingAlerts) Alerts(ctx context.Context, _, _ string, _, _ time.Time) ([]healthmodels.Alert, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func (hangingAlerts) FiredAlerts(ctx context.Context, _ time.Time) ([]healthmodels.Alert, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// A live read that hangs gives up after the page limit, so the page answers without it; an alert rule's read waits
// for RuleReadTimeout.
func TestLiveReadsGiveUp(t *testing.T) {
	defer core.SetPageReadTimeout(50 * time.Millisecond)()
	o := core.Optional{Sources: healthmodels.Sources{hangingAlerts{dstest.Source{Prefix: "az/", Model: "shop"}}}}
	start := time.Now()
	_, err := o.Alerts(context.Background(), "az/shop", "", time.Now().Add(-time.Hour), time.Now())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v; want the deadline", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("gave up after %v; want about the limit", d)
	}

	ctx, cancel := core.LiveReadContext(healthmodels.AsRuleRead(context.Background()))
	defer cancel()
	if dl, ok := ctx.Deadline(); !ok || time.Until(dl) < core.RuleReadTimeout-time.Second {
		t.Errorf("a rule's read has deadline %v; want about %v", time.Until(dl), core.RuleReadTimeout)
	}
}
