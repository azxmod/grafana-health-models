package datasource

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// alertingSource is a dstest.Source with alerts, fired at the given times.
type alertingSource struct {
	dstest.Source
	fired []time.Time
}

var _ healthmodels.AlertSource = alertingSource{}

func (a alertingSource) Alerts(_ context.Context, modelID, _ string, _, _ time.Time) ([]healthmodels.Alert, error) {
	return []healthmodels.Alert{{ID: a.Prefix + "alert", ModelID: modelID}}, nil
}
func (a alertingSource) FiredAlerts(context.Context, time.Time) ([]healthmodels.Alert, error) {
	var list []healthmodels.Alert
	for _, t := range a.fired {
		list = append(list, healthmodels.Alert{ID: a.Prefix + t.Format(time.Kitchen), Fired: t, ModelID: a.Prefix + a.Model})
	}
	return list, nil
}

// brokenSource is a dstest.Source that can't list its models or its fired alerts; its connection test reports n, or
// fails when n is negative.
type brokenSource struct {
	dstest.Source
	n int
}

var (
	_ healthmodels.AlertSource   = brokenSource{}
	_ healthmodels.AccessChecker = brokenSource{}
)

func (b brokenSource) SourceName() string { return "broken " + b.Prefix }
func (b brokenSource) Models(context.Context) ([]healthmodels.Model, error) {
	return nil, errors.New("forbidden")
}
func (b brokenSource) Alerts(context.Context, string, string, time.Time, time.Time) ([]healthmodels.Alert, error) {
	return nil, nil
}
func (b brokenSource) FiredAlerts(context.Context, time.Time) ([]healthmodels.Alert, error) {
	return nil, errors.New("throttled")
}
func (b brokenSource) CheckAccess(context.Context) (int, error) {
	if b.n < 0 {
		return 0, errors.New("unauthorized")
	}
	return b.n, nil
}

func query(t *testing.T, d *Datasource, json string) backend.DataResponse {
	t.Helper()
	return d.query(context.Background(), backend.DataQuery{RefID: "A", JSON: []byte(json),
		TimeRange: backend.TimeRange{From: time.Now().Add(-time.Hour), To: time.Now()}})
}

func TestModelListFromEverySource(t *testing.T) {
	d := ds(core.Env{Sources: healthmodels.Sources{dstest.Source{Prefix: "/", Model: "shop"}, dstest.Source{Prefix: "other/", Model: "payments"}}})
	r := query(t, d, `{"queryType":"modelList"}`)
	if r.Error != nil {
		t.Fatal(r.Error)
	}
	f := r.Frames[0]
	var got []string
	for i := 0; i < f.Rows(); i++ {
		got = append(got, dstest.Col(f, "text").At(i).(string)+"="+dstest.Col(f, "value").At(i).(string))
	}
	if strings.Join(got, ",") != "payments=other/payments,shop=/shop" {
		t.Errorf("modelList = %v; want both sources' models", got)
	}
}

func TestQueryPicksTheSourceByModelID(t *testing.T) {
	d := ds(core.Env{Sources: healthmodels.Sources{dstest.Source{Prefix: "/", Model: "shop"}, dstest.Source{Prefix: "other/", Model: "payments"}}})
	for id, want := range map[string]string{"/shop": "shop", "other/payments": "payments"} {
		r := query(t, d, `{"queryType":"entityList","modelId":"`+id+`"}`)
		if r.Error != nil || r.Frames[0].Rows() != 1 || dstest.Col(r.Frames[0], "text").At(0) != want {
			t.Errorf("entityList for %q = %v, %v; want the entity of its source", id, r.Frames, r.Error)
		}
	}
	// No source for a custom model yet: a clear error, a bad request
	r := query(t, d, `{"queryType":"graph","modelId":"custom/x"}`)
	if r.Error == nil || r.Error.Error() != `no source for health model "custom/x"` || r.Status != backend.StatusBadRequest {
		t.Errorf("graph for custom/x = %v (%d); want no source", r.Error, r.Status)
	}
}

func TestOptionalFeaturesPerSource(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	t1, t2, t3 := now.Add(-3*time.Hour), now.Add(-2*time.Hour), now.Add(-time.Hour)
	o := core.Optional{Sources: healthmodels.Sources{
		alertingSource{dstest.Source{Prefix: "/", Model: "shop"}, []time.Time{t3, t1}},
		dstest.Source{Prefix: "plain/", Model: "payments"},
		alertingSource{dstest.Source{Prefix: "other/", Model: "search"}, []time.Time{t2}},
	}}
	// Alerts go to the model's source; a source without them says so
	if a, err := o.Alerts(ctx, "other/search", "", now, now); err != nil || a[0].ID != "other/alert" {
		t.Errorf("Alerts = %v, %v; want the other source's", a, err)
	}
	if _, err := o.Alerts(ctx, "plain/payments", "", now, now); err == nil || !strings.Contains(err.Error(), "no alerts") {
		t.Errorf("Alerts of a source without them: %v", err)
	}
	if _, err := o.Alerts(ctx, "custom/x", "", now, now); !errors.Is(err, healthmodels.ErrNoSource) {
		t.Errorf("Alerts of no source: %v", err)
	}
	// Fired alerts come from every source with alerts, newest first
	fired, _, err := o.FiredAlerts(ctx, now.Add(-time.Hour), nil)
	if err != nil || len(fired) != 3 || !fired[0].Fired.Equal(t3) || !fired[1].Fired.Equal(t2) || !fired[2].Fired.Equal(t1) ||
		fired[1].ModelID != "other/search" {
		t.Errorf("FiredAlerts = %v, %v; want all three, newest first", fired, err)
	}
	// Features the fake doesn't have
	if _, err := o.AlertByID(ctx, "/alerts/a"); err == nil || !strings.Contains(err.Error(), "no acknowledging") {
		t.Errorf("AlertByID: %v", err)
	}
	if _, err := o.ResourceHealthEvents(ctx, "/shop", "/r", now, now); err == nil || !strings.Contains(err.Error(), "no Resource Health") {
		t.Errorf("ResourceHealthEvents: %v", err)
	}
	if err := o.WithDefinitions(ctx, "/shop", &healthmodels.Entity{}); err != nil {
		t.Errorf("WithDefinitions without definitions: %v", err)
	}
	if _, err := o.CheckAccess(ctx); err == nil {
		t.Error("CheckAccess without a source that can be tested succeeded")
	}
	if _, _, err := (core.Optional{Sources: healthmodels.Sources{dstest.Source{Prefix: "/", Model: "shop"}}}).FiredAlerts(ctx, now, nil); err == nil {
		t.Error("FiredAlerts without a source with alerts succeeded")
	}
}

func TestModelListsKeepTheSourcesThatWork(t *testing.T) {
	d := ds(core.Env{Sources: healthmodels.Sources{dstest.Source{Prefix: "/", Model: "shop"}, brokenSource{Source: dstest.Source{Prefix: "other/", Model: "payments"}}}})
	r := query(t, d, `{"queryType":"modelList"}`)
	if r.Error != nil || r.Frames[0].Rows() != 1 || dstest.Col(r.Frames[0], "value").At(0) != "/shop" {
		t.Errorf("modelList = %v, %v; want the working source's model", r.Frames, r.Error)
	}
	// modelStatus: the failed source is a row with its error
	r = query(t, d, `{"queryType":"modelStatus"}`)
	if r.Error != nil {
		t.Fatal(r.Error)
	}
	f := r.Frames[0]
	if f.Rows() != 2 || dstest.Col(f, "Model").At(0) != "shop" || dstest.Col(f, "Error").At(0) != "" ||
		dstest.Col(f, "Model").At(1) != "broken other/" || dstest.Col(f, "id").At(1) != "" || dstest.Col(f, "Error").At(1) != "forbidden" {
		t.Errorf("modelStatus rows = %d; want shop and the broken source with its error", f.Rows())
	}
	// Every source failing is an error
	d = ds(core.Env{Sources: healthmodels.Sources{brokenSource{Source: dstest.Source{Prefix: "/", Model: "shop"}}}})
	for _, qt := range []string{"modelList", "modelStatus"} {
		if r := query(t, d, `{"queryType":"`+qt+`"}`); r.Error == nil || r.Error.Error() != "forbidden" {
			t.Errorf("%s with every source failing: %v; want its error", qt, r.Error)
		}
	}
}

// healthySource is an alertingSource whose root entity is Healthy, with one more entity.
type healthySource struct{ alertingSource }

func (h healthySource) Models(context.Context) ([]healthmodels.Model, error) {
	return []healthmodels.Model{{ID: h.Prefix + h.Model, Name: h.Model}}, nil
}
func (h healthySource) Entities(context.Context, string) ([]healthmodels.Entity, error) {
	root := healthmodels.Entity{Name: h.Model}
	root.Properties.HealthState = "Healthy"
	child := healthmodels.Entity{Name: "web"}
	child.Properties.HealthState = "Unhealthy"
	return []healthmodels.Entity{child, root}, nil
}

func TestModelStatusStateAndActiveAlerts(t *testing.T) {
	now := time.Now()
	d := ds(core.Env{Sources: healthmodels.Sources{
		healthySource{alertingSource{dstest.Source{Prefix: "/", Model: "shop"}, []time.Time{now, now.Add(-time.Hour)}}},
		dstest.Source{Prefix: "plain/", Model: "payments"},
		brokenSource{Source: dstest.Source{Prefix: "broken/", Model: "search"}},
	}})
	r := query(t, d, `{"queryType":"modelStatus"}`)
	if r.Error != nil {
		t.Fatal(r.Error)
	}
	f := r.Frames[0]
	type row struct {
		state  string
		active *int64
	}
	got := map[string]row{}
	for i := 0; i < f.Rows(); i++ {
		got[dstest.Col(f, "Model").At(i).(string)] = row{dstest.Col(f, "State").At(i).(string), dstest.Col(f, "Active alerts").At(i).(*int64)}
	}
	// The root's state, not the worst entity's; the alerts of its source, one read for every model
	if s := got["shop"]; s.state != "Healthy" || s.active == nil || *s.active != 2 {
		t.Errorf("shop = %+v; want Healthy with 2 active alerts", s)
	}
	// A root without a state is Unknown; a source without alerts has no count
	if p := got["payments"]; p.state != "Unknown" || p.active != nil {
		t.Errorf("payments = %+v; want Unknown, no count", p)
	}
	// The broken source can't list its models (a row with its error) nor read its alerts (a notice)
	if b := got["broken broken/"]; b.state != "" || b.active != nil {
		t.Errorf("broken source = %+v; want no state, no count", b)
	}
	if f.Meta == nil || len(f.Meta.Notices) != 1 || !strings.Contains(f.Meta.Notices[0].Text, "throttled") {
		t.Errorf("notices = %v; want the broken source's alerts error", f.Meta)
	}
}

func TestAlertIDsWithoutSource(t *testing.T) {
	ctx := context.Background()
	o := core.Optional{Sources: healthmodels.Sources{dstest.Source{Prefix: "/", Model: "shop"}}}
	for _, id := range []string{"", "custom/a"} {
		_, err := o.AlertByID(ctx, id)
		_, err2 := o.Acknowledge(ctx, id, nil)
		for _, e := range []error{err, err2} {
			if !errors.Is(e, healthmodels.ErrNoSource) || e.Error() != `no source for alert "`+id+`"` {
				t.Errorf("alert %q: %v; want no source for alert", id, e)
			}
		}
	}
}

func TestFiredAlertsAndCheckAccessAcrossSources(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	shop := alertingSource{dstest.Source{Prefix: "/", Model: "shop"}, []time.Time{now}}
	// One source failing fails the fired alerts (the rule alerts on it rather than going quiet)
	o := core.Optional{Sources: healthmodels.Sources{shop, brokenSource{Source: dstest.Source{Prefix: "other/", Model: "payments"}}}}
	if _, _, err := o.FiredAlerts(ctx, now, nil); err == nil || err.Error() != "throttled" {
		t.Errorf("FiredAlerts with a failing source: %v", err)
	}
	// The connection test sums the sources' counts; one failing fails it
	o = core.Optional{Sources: healthmodels.Sources{brokenSource{dstest.Source{Prefix: "/", Model: "a"}, 2}, shop, brokenSource{dstest.Source{Prefix: "other/", Model: "b"}, 3}}}
	if n, err := o.CheckAccess(ctx); err != nil || n != 5 {
		t.Errorf("CheckAccess = %d, %v; want 5", n, err)
	}
	o = core.Optional{Sources: healthmodels.Sources{brokenSource{dstest.Source{Prefix: "/", Model: "a"}, 2}, brokenSource{dstest.Source{Prefix: "other/", Model: "b"}, -1}}}
	if _, err := o.CheckAccess(ctx); err == nil || err.Error() != "unauthorized" {
		t.Errorf("CheckAccess with a failing source: %v", err)
	}
}

// nestingSource is a dstest.Source whose entity named after its model nests the model nested (an ID of any source).
type nestingSource struct {
	dstest.Source
	nested string
}

var _ healthmodels.Nester = nestingSource{}

func (n nestingSource) NestedModel(e healthmodels.Entity) (string, string) {
	if e.Name == n.Model {
		return n.nested, "gateway"
	}
	return "", ""
}

func TestNestedModelNamedByItsSource(t *testing.T) {
	d := ds(core.Env{Sources: healthmodels.Sources{nestingSource{dstest.Source{Prefix: "/", Model: "shop"}, "other/payments"}, dstest.Source{Prefix: "other/", Model: "payments"}}})
	r := query(t, d, `{"queryType":"graph","modelId":"/shop"}`)
	if r.Error != nil {
		t.Fatal(r.Error)
	}
	field := func(name string) string {
		f, _ := r.Frames[0].FieldByName(name)
		return f.At(0).(string)
	}
	if field("nestedModel") != "other/payments" || field("nestedModelName") != "payments" || field("nestedEntity") != "gateway" {
		t.Errorf("nested = %q, %q, %q; want the ID, the name from the nested model's source and the entity",
			field("nestedModel"), field("nestedModelName"), field("nestedEntity"))
	}
	// A source without nested models, an entity that nests none
	o := d.Opt()
	if n := o.NestedModel("other/payments", healthmodels.Entity{Name: "payments"}); n != (core.NestedRef{}) {
		t.Errorf("a source without nested models nests %+v", n)
	}
	if n := o.NestedModel("/shop", healthmodels.Entity{Name: "web"}); n != (core.NestedRef{}) {
		t.Errorf("an entity that nests none nests %+v", n)
	}
}

func TestAzureAlertLinkResolvesUniqueNames(t *testing.T) {
	ctx := context.Background()
	d := ds(core.Env{Sources: healthmodels.Sources{dstest.Source{Prefix: "/", Model: "shop"}, dstest.Source{Prefix: "other/", Model: "payments"}, dstest.Source{Prefix: "custom/", Model: "Shop"}}})
	if id, err := d.resolveModel(ctx, "", "payments"); err != nil || id != "other/payments" {
		t.Errorf("payments = %q, %v", id, err)
	}
	if _, err := d.resolveModel(ctx, "", "shop"); err == nil || !strings.Contains(err.Error(), "2 health models are named") {
		t.Errorf("a name two sources have: %v; want it refused", err)
	}
	if id, err := d.resolveModel(ctx, "custom/Shop", "shop"); err != nil || id != "custom/Shop" {
		t.Errorf("modelId = %q, %v; want it as given", id, err)
	}
	if _, err := d.resolveModel(ctx, "", "search"); err == nil {
		t.Error("an unknown name resolved")
	}
}

func TestModelNameResource(t *testing.T) {
	d := ds(core.Env{Sources: healthmodels.Sources{dstest.Source{Prefix: "/", Model: "shop"}, dstest.Source{Prefix: "other/", Model: "payments"}}})
	for id, want := range map[string]string{"other/payments": `{"name":"payments"}`, "custom/x": `{"name":""}`} {
		var got string
		err := d.CallResource(context.Background(), &backend.CallResourceRequest{Method: "GET", Path: "model-name",
			URL: "model-name?id=" + url.QueryEscape(id)}, backend.CallResourceResponseSenderFunc(func(r *backend.CallResourceResponse) error {
			got = string(r.Body)
			return nil
		}))
		if err != nil || got != want {
			t.Errorf("model-name?id=%s = %s, %v; want %s", id, got, err, want)
		}
	}
}
