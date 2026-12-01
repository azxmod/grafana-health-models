package datasource

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// notReadySource is a source whose fired alerts can't be read yet (a custom model after a start).
type notReadySource struct {
	dstest.Source
	ready bool
}

var _ healthmodels.AlertSource = (*notReadySource)(nil)

func (*notReadySource) Alerts(context.Context, string, string, time.Time, time.Time) ([]healthmodels.Alert, error) {
	return nil, nil
}
func (n *notReadySource) FiredAlerts(context.Context, time.Time) ([]healthmodels.Alert, error) {
	if n.ready {
		return nil, nil
	}
	return nil, fmt.Errorf("custom health model %q: %w", "shop", healthmodels.ErrNotReady)
}

// fakeClock is a notReadyTracker's clock.
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

const firedQuery = `{"queryType":"firedAlerts"}`

// A source that isn't ready answers firedAlerts with no frames (no data for the rules, which keep their alerts), not
// an error; nothing fired is one series at 0; another error still fails the query.
func TestFiredAlertsNotReadyIsNoData(t *testing.T) {
	r := query(t, ds(core.Env{Sources: healthmodels.Sources{&notReadySource{Source: dstest.Source{Prefix: "/", Model: "shop"}}}}), firedQuery)
	if r.Error != nil || len(r.Frames) != 0 {
		t.Errorf("not ready: error %v, %d frames; want no error and no frames", r.Error, len(r.Frames))
	}
	r = query(t, ds(core.Env{Sources: healthmodels.Sources{alertingSource{dstest.Source{Prefix: "/", Model: "shop"}, nil}}}), firedQuery)
	if r.Error != nil || len(r.Frames) != 1 || dstest.Col(r.Frames[0], "Alert").At(0).(float64) != 0 || len(dstest.Col(r.Frames[0], "Alert").Labels) != 0 {
		t.Errorf("nothing fired: %v, %v; want one unlabeled series at 0", r.Error, r.Frames)
	}
	r = query(t, ds(core.Env{Sources: healthmodels.Sources{brokenSource{Source: dstest.Source{Prefix: "/", Model: "shop"}}}}), firedQuery)
	if r.Error == nil {
		t.Error("a throttled read must still fail the query")
	}
}

// One source not being ready doesn't hide the others' alerts, and doesn't hide their errors.
func TestNotReadySourceDoesNotHideTheOthers(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	shop := alertingSource{dstest.Source{Prefix: "/", Model: "shop"}, []time.Time{now}}
	starting := &notReadySource{Source: dstest.Source{Prefix: "custom/", Model: "online"}}
	tr := core.NewNotReadyTracker(30 * time.Second)

	// The ready source's alerts come first or last in the list alike
	for _, srcs := range []healthmodels.Sources{{starting, shop}, {shop, starting}} {
		alerts, skipped, err := core.Optional{Sources: srcs}.FiredAlerts(ctx, now, tr)
		if err != nil || skipped != 1 || len(alerts) != 1 {
			t.Errorf("a source not ready: %d alerts, %d skipped, %v; want the other's alert", len(alerts), skipped, err)
		}
	}
	// A real error of another source still fails the read, wherever it is
	for _, srcs := range []healthmodels.Sources{{starting, brokenSource{Source: dstest.Source{Prefix: "x/", Model: "b"}}}, {brokenSource{Source: dstest.Source{Prefix: "x/", Model: "b"}}, starting}} {
		if _, _, err := (core.Optional{Sources: srcs}).FiredAlerts(ctx, now, tr); err == nil || err.Error() != "throttled" {
			t.Errorf("a failing source next to one not ready: %v; want its error", err)
		}
	}
}

// No data is only for the grace period: a source still not ready after max(3 checks, 2 minutes) is an error, and a
// read that works starts the period again.
func TestNotReadyIsNoDataOnlyForTheGracePeriod(t *testing.T) {
	clock := &fakeClock{time.Now()}
	src := &notReadySource{Source: dstest.Source{Prefix: "custom/", Model: "online"}}
	tr := core.NewNotReadyTracker(30 * time.Second)
	tr.SetClock(clock.now)
	d := dsWith(core.Env{Sources: healthmodels.Sources{src}}, tr)
	if tr.Grace() != 2*time.Minute {
		t.Fatalf("grace = %s; want 2m for a 30s check", tr.Grace())
	}
	start := clock.t
	for _, at := range []time.Duration{0, time.Minute, 119 * time.Second} {
		clock.t = start.Add(at)
		if r := query(t, d, firedQuery); r.Error != nil || len(r.Frames) != 0 {
			t.Errorf("after %s: %v, %d frames; want no data", at, r.Error, len(r.Frames))
		}
	}
	clock.t = start.Add(121 * time.Second)
	r := query(t, d, firedQuery)
	if r.Error == nil || !strings.Contains(r.Error.Error(), "still not ready") {
		t.Errorf("after the grace period: %v; want an error", r.Error)
	}
	// It works once, and the period starts again at the next failure
	src.ready = true
	if r := query(t, d, firedQuery); r.Error != nil || len(r.Frames) != 1 {
		t.Fatalf("ready: %v, %d frames", r.Error, len(r.Frames))
	}
	src.ready = false
	if r := query(t, d, firedQuery); r.Error != nil || len(r.Frames) != 0 {
		t.Errorf("not ready again: %v, %d frames; want no data for another grace period", r.Error, len(r.Frames))
	}
}

func TestGraceFollowsTheCheckInterval(t *testing.T) {
	for in, want := range map[string]time.Duration{`{}`: 2 * time.Minute, `{"checkInterval":"10s"}`: 2 * time.Minute,
		`{"checkInterval":"1m"}`: 3 * time.Minute, `{"checkInterval":"5m"}`: 15 * time.Minute, `{"checkInterval":"?"}`: 2 * time.Minute} {
		if got := core.NewNotReadyTracker(core.CheckIntervalOf([]byte(in))).Grace(); got != want {
			t.Errorf("%s: grace %s, want %s", in, got, want)
		}
	}
}
