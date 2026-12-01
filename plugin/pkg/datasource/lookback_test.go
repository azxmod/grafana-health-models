package datasource

import (
	"context"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// sinceSource records the since its fired alerts are read with.
type sinceSource struct {
	dstest.Source
	retention time.Duration
	since     *time.Time
}

var (
	_ healthmodels.AlertSource = sinceSource{}
	_ healthmodels.Retainer    = sinceSource{}
)

func (s sinceSource) Retention() time.Duration { return s.retention }
func (s sinceSource) Alerts(context.Context, string, string, time.Time, time.Time) ([]healthmodels.Alert, error) {
	return nil, nil
}
func (s sinceSource) FiredAlerts(_ context.Context, since time.Time) ([]healthmodels.Alert, error) {
	*s.since = since
	return nil, nil
}

// Each source is asked for fired alerts from its own look-back: 30 days, or its retention when shorter, also when
// it keeps everything.
func TestFiredAlertsLookBackPerSource(t *testing.T) {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	var azure, forever, short time.Time
	o := core.Optional{Sources: healthmodels.Sources{
		sinceSource{dstest.Source{Prefix: "/", Model: "a"}, 30 * day, &azure},
		sinceSource{dstest.Source{Prefix: "custom/", Model: "b"}, 0, &forever},
		sinceSource{dstest.Source{Prefix: "short/", Model: "c"}, 6 * time.Hour, &short},
	}}
	if _, _, err := o.FiredAlerts(context.Background(), now, nil); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		got  time.Time
		back time.Duration
	}{"azure": {azure, 30 * day}, "unlimited": {forever, 30 * day}, "short": {short, 6 * time.Hour}} {
		if !c.got.Equal(now.Add(-c.back)) {
			t.Errorf("%s source: since = %v, want %v before now", name, c.got, c.back)
		}
	}
}
