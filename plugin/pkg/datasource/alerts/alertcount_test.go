package alerts

import (
	"context"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// listed answers Alerts with what it was given, whatever the range.
type listed struct {
	dstest.Source
	alerts []healthmodels.Alert
}

var _ healthmodels.AlertSource = listed{}

func (l listed) Alerts(context.Context, string, string, time.Time, time.Time) ([]healthmodels.Alert, error) {
	return l.alerts, nil
}
func (listed) FiredAlerts(context.Context, time.Time) ([]healthmodels.Alert, error) { return nil, nil }

func TestActiveOnlyAndAlertCount(t *testing.T) {
	now := time.Now()
	resolved := now.Add(-time.Hour)
	src := listed{Source: dstest.Source{Prefix: "/", Model: "shop"}, alerts: []healthmodels.Alert{
		// fired three days before the range and still fires
		{Name: "old", EntityName: "web", Condition: "Fired", Fired: now.Add(-72 * time.Hour)},
		{Name: "new", EntityName: "web", Condition: "Fired", Fired: now.Add(-30 * time.Minute)},
		{Name: "done", EntityName: "api", Condition: "Resolved", Fired: now.Add(-2 * time.Hour), Resolved: &resolved},
	}}
	d := ds(core.Env{Sources: healthmodels.Sources{src}, App: allAlerts()})

	all := query(t, d, `{"queryType":"alerts","modelId":"/shop"}`)
	if all.Error != nil || all.Frames[0].Rows() != 2 {
		t.Fatalf("alerts = %v; want 2 rows: the two still firing on web are one incident", all.Error)
	}
	active := query(t, d, `{"queryType":"alerts","modelId":"/shop","activeOnly":true}`)
	if active.Frames[0].Rows() != 2 {
		t.Fatalf("activeOnly rows = %d, want the 2 firing", active.Frames[0].Rows())
	}
	f := query(t, d, `{"queryType":"alertCount","modelId":"/shop"}`).Frames[0]
	if f.Rows() != 1 || dstest.Col(f, "Active").At(0) != int64(2) {
		t.Fatalf("alertCount = %v, want Active 2", f.Fields)
	}
}

func TestAlertCountRaisedCountsTheTimeRange(t *testing.T) {
	now := time.Now()
	alerts := []healthmodels.Alert{
		{Condition: "Fired", Fired: now.Add(-72 * time.Hour)},
		{Condition: "Fired", Fired: now.Add(-30 * time.Minute)},
	}
	f := alertCountFrame(alerts, now.Add(-time.Hour), now)
	if dstest.Col(f, "Active").At(0) != int64(2) || dstest.Col(f, "Raised").At(0) != int64(1) {
		t.Fatalf("Active %v, Raised %v; want 2 and 1", dstest.Col(f, "Active").At(0), dstest.Col(f, "Raised").At(0))
	}
}

func TestAlertCountIsZeroNotEmpty(t *testing.T) {
	for _, src := range []healthmodels.Source{listed{Source: dstest.Source{Prefix: "/", Model: "shop"}}, dstest.Source{Prefix: "/", Model: "shop"}} {
		d := ds(core.Env{Sources: healthmodels.Sources{src}})
		f := query(t, d, `{"queryType":"alertCount","modelId":"/shop"}`).Frames[0]
		if f.Rows() != 1 || dstest.Col(f, "Active").At(0) != int64(0) || dstest.Col(f, "Raised").At(0) != int64(0) {
			t.Fatalf("alertCount with no alerts = %v, want one row of 0, 0", f.Fields)
		}
	}
}
