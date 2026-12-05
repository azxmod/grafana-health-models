package datasource

import (
	"context"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// olderSource answers its alerts with an older read, and says so.
type olderSource struct{ dstest.Source }

func (olderSource) Alerts(ctx context.Context, _, _ string, _, _ time.Time) ([]healthmodels.Alert, error) {
	healthmodels.NoteStale(ctx, healthmodels.StaleRead{Age: 2 * time.Minute, Throttled: true})
	return []healthmodels.Alert{{EntityName: "web", Condition: "Fired", Fired: time.Now().Add(-10 * time.Minute)}}, nil
}
func (olderSource) FiredAlerts(context.Context, time.Time) ([]healthmodels.Alert, error) {
	return nil, nil
}

// Every frame made from an older list of alerts has its age in meta.custom, for the panel that says it; only the alerts
// table has the notice, because Grafana shows a notice as a warning on every panel that uses the frame.
func TestOlderAlertsAreAnAgeOnEveryFrameAndANoticeOnTheAlertsTable(t *testing.T) {
	d := ds(core.Env{Sources: healthmodels.Sources{olderSource{dstest.Source{Prefix: "/", Model: "a"}}},
		App: dstest.Settings(appdata.AppSettings{Models: map[string]appdata.ModelSettings{}})})
	run := func(json string) *data.Frame {
		t.Helper()
		r := d.query(context.Background(), backend.DataQuery{RefID: "A", JSON: []byte(json),
			TimeRange: backend.TimeRange{From: time.Now().Add(-time.Hour), To: time.Now()}})
		if r.Error != nil || len(r.Frames) == 0 {
			t.Fatalf("%s: %v", json, r.Error)
		}
		return r.Frames[0]
	}
	count := run(`{"queryType":"alertCount","modelId":"/a"}`)
	if c, _ := count.Meta.Custom.(map[string]any); c["alertsAgeSeconds"] != int64(120) || len(count.Meta.Notices) != 0 {
		t.Errorf("alertCount: custom %v, notices %v", count.Meta.Custom, count.Meta.Notices)
	}
	table := run(`{"queryType":"alerts","modelId":"/a"}`)
	if c, _ := table.Meta.Custom.(map[string]any); c["alertsAgeSeconds"] != int64(120) ||
		len(table.Meta.Notices) != 1 || table.Meta.Notices[0].Severity != data.NoticeSeverityInfo {
		t.Errorf("alerts: custom %v, notices %v", table.Meta.Custom, table.Meta.Notices)
	}
}
