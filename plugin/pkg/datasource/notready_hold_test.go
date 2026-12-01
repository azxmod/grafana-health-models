package datasource

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// firingSource is a source with one fired alert.
type firingSource struct{ dstest.Source }

var _ healthmodels.AlertSource = firingSource{}

func (firingSource) Alerts(context.Context, string, string, time.Time, time.Time) ([]healthmodels.Alert, error) {
	return nil, nil
}
func (f firingSource) FiredAlerts(context.Context, time.Time) ([]healthmodels.Alert, error) {
	return []healthmodels.Alert{{ID: "/alerts/a1", ModelID: f.Prefix + f.Model, EntityName: f.Model, Condition: "Fired",
		SourceCreatedID: "m-k_x_Unhealthy_1", Fired: time.Now()}}, nil
}

// While a source is not ready the whole answer is no data, the other sources' alerts included: a partial list would
// make the open alerts of the missing source look resolved, and they would fire again once it is back. They come
// back when the source is ready; when the grace period ends it is an error; a real error is never hidden.
func TestAlertsOfOtherSourcesWaitForASourceThatIsNotReady(t *testing.T) {
	clock := &fakeClock{time.Now()}
	start := clock.t
	starting := &notReadySource{Source: dstest.Source{Prefix: "custom/", Model: "online"}}
	tr := core.NewNotReadyTracker(30 * time.Second)
	tr.SetClock(clock.now)
	d := dsWith(core.Env{Sources: healthmodels.Sources{firingSource{dstest.Source{Prefix: "/", Model: "shop"}}, starting}, App: dstest.Settings(dstest.AzureShop())}, tr)

	if r := query(t, d, firedQuery); r.Error != nil || len(r.Frames) != 0 {
		t.Errorf("a source not ready: %v, %d frames; want no data, not the other source's alert", r.Error, len(r.Frames))
	}
	clock.t = start.Add(time.Minute)
	if r := query(t, d, firedQuery); r.Error != nil || len(r.Frames) != 0 {
		t.Errorf("still within the grace period: %v, %d frames; want no data", r.Error, len(r.Frames))
	}
	// Ready: the alerts of every source are back
	starting.ready = true
	if r := query(t, d, firedQuery); r.Error != nil || len(r.Frames) != 1 || dstest.Col(r.Frames[0], "Alert").Labels["model_id"] != "/shop" {
		t.Errorf("ready: %v, %v; want the other source's alert", r.Error, r.Frames)
	}
	// Not ready again, and past the grace period: an error
	starting.ready = false
	query(t, d, firedQuery)
	clock.t = start.Add(time.Minute + 3*time.Minute)
	if r := query(t, d, firedQuery); r.Error == nil || !strings.Contains(r.Error.Error(), "still not ready") {
		t.Errorf("past the grace period: %v; want an error", r.Error)
	}

	// A real error of another source is an error, not no data, whatever the order
	for _, srcs := range []healthmodels.Sources{
		{&notReadySource{Source: dstest.Source{Prefix: "custom/", Model: "online"}}, brokenSource{Source: dstest.Source{Prefix: "x/", Model: "b"}}},
		{brokenSource{Source: dstest.Source{Prefix: "x/", Model: "b"}}, &notReadySource{Source: dstest.Source{Prefix: "custom/", Model: "online"}}},
	} {
		d := dsWith(core.Env{Sources: srcs}, core.NewNotReadyTracker(30*time.Second))
		if r := query(t, d, firedQuery); r.Error == nil || !strings.Contains(r.Error.Error(), "throttled") {
			t.Errorf("a failing source next to one not ready: %v; want its error", r.Error)
		}
	}
}
