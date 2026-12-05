package alerts

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// perModel answers a model's alerts by its ID: an error for "/bad", a stale read's note for "/old".
type perModel struct {
	dstest.Source
	err error
}

func (p perModel) Alerts(ctx context.Context, id, _ string, _, _ time.Time) ([]healthmodels.Alert, error) {
	switch id {
	case "/bad":
		return nil, p.err
	case "/old":
		healthmodels.NoteStale(ctx, healthmodels.StaleRead{Age: 2 * time.Minute, Throttled: true})
	}
	return []healthmodels.Alert{{Name: "in " + id, EntityName: "web", Condition: "Fired", Fired: time.Now().Add(-10 * time.Minute)}}, nil
}
func (perModel) FiredAlerts(context.Context, time.Time) ([]healthmodels.Alert, error) {
	return nil, nil
}

// everyAlert is the settings of the models of these tests: the defaults.
func everyAlert() dstest.Settings { return dstest.Settings(appdata.AppSettings{}) }

// A query with modelIds is one table with the alerts of every model, each row with its model's ID.
func TestAlertsOfSeveralModelsAreOneTable(t *testing.T) {
	d := ds(core.Env{Sources: healthmodels.Sources{perModel{Source: dstest.Source{Prefix: "/", Model: "a"}}}, App: everyAlert()})
	r := query(t, d, `{"queryType":"alerts","modelIds":["/a","/b","/c"]}`)
	if r.Error != nil || len(r.Frames) != 1 {
		t.Fatalf("%v, %d frames", r.Error, len(r.Frames))
	}
	f := r.Frames[0]
	models, _ := f.FieldByName("modelId")
	if f.Rows() != 3 || models.At(0) == models.At(1) || models.At(1) == models.At(2) {
		t.Errorf("%d rows, models %v %v %v", f.Rows(), models.At(0), models.At(1), models.At(2))
	}
	if f.Meta != nil && len(f.Meta.Notices) > 0 {
		t.Errorf("notices %v", f.Meta.Notices)
	}
}

// A model that can't be read is named in one notice, the others are listed; when none can be read it is the error.
func TestAlertsOfSeveralModelsNameOneNoticeForTheOnesThatFail(t *testing.T) {
	src := perModel{Source: dstest.Source{Prefix: "/", Model: "a"}, err: errors.New("boom")}
	d := ds(core.Env{Sources: healthmodels.Sources{src}, App: everyAlert()})
	r := query(t, d, `{"queryType":"alerts","modelIds":["/a","/bad","/c"]}`)
	if r.Error != nil || r.Frames[0].Rows() != 2 || len(r.Frames[0].Meta.Notices) != 1 {
		t.Fatalf("%v, %d rows, meta %+v", r.Error, r.Frames[0].Rows(), r.Frames[0].Meta)
	}
	if r := query(t, d, `{"queryType":"alerts","modelIds":["/bad"]}`); r.Error == nil {
		t.Error("no model could be read, and no error")
	}
}

// Blank model IDs are no models: no per-model error, an empty table.
func TestAlertsOfSeveralModelsLeaveBlankIDsOut(t *testing.T) {
	d := ds(core.Env{Sources: healthmodels.Sources{perModel{Source: dstest.Source{Prefix: "/", Model: "a"}}}, App: everyAlert()})
	r := query(t, d, `{"queryType":"alerts","modelIds":["", " "]}`)
	if r.Error != nil || len(r.Frames) != 1 || r.Frames[0].Rows() != 0 {
		t.Errorf("%v, %+v", r.Error, r.Frames)
	}
	r = query(t, d, `{"queryType":"alerts","modelIds":["","/a"]}`)
	if r.Error != nil || r.Frames[0].Rows() != 1 || r.Frames[0].Meta != nil && len(r.Frames[0].Meta.Notices) > 0 {
		t.Errorf("%v, %+v", r.Error, r.Frames[0].Meta)
	}
}

// A list answered with an older read says how old and why, once, however many models were read.
func TestAlertsOfSeveralModelsSayTheListIsOlder(t *testing.T) {
	d := ds(core.Env{Sources: healthmodels.Sources{perModel{Source: dstest.Source{Prefix: "/", Model: "a"}}}, App: everyAlert()})
	r := query(t, d, `{"queryType":"alerts","modelIds":["/old","/a"]}`)
	n := r.Frames[0].Meta.Notices
	if len(n) != 1 || n[0].Text != "Azure throttled the alert read; showing the list from 2 min ago" {
		t.Errorf("notices %+v", n)
	}
	r = query(t, d, `{"queryType":"alerts","modelId":"/old"}`)
	if n := r.Frames[0].Meta.Notices; len(n) != 1 {
		t.Errorf("the single model's notices %+v", n)
	}
}
