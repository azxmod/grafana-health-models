package datasource

import (
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Custom models keep their own alerts whatever the setting, and the home page's column and counts follow the source.
func TestModelStatusShowsTheAlertsSource(t *testing.T) {
	d := ds(core.Env{
		Sources: healthmodels.Sources{dstest.AzureLike{Source: dstest.Source{Prefix: "/", Model: "shop"}, Changed: time.Now()}, everywhereSource{dstest.Source{Prefix: "custom/", Model: "demo"}}},
		App:     dstest.Settings(dstest.GrafanaShop()),
	})
	r := query(t, d, `{"queryType":"modelStatus"}`)
	if r.Error != nil {
		t.Fatal(r.Error)
	}
	f := r.Frames[0]
	col := func(name string) *data.Field { fl, _ := f.FieldByName(name); return fl }
	got := map[string][4]any{}
	for i := 0; i < f.Rows(); i++ {
		active := col("Active alerts").At(i).(*int64)
		got[col("Model").At(i).(string)] = [4]any{col("Alerts source").At(i), col("Entities with alerts").At(i), *active, col("Alerts choice").At(i)}
	}
	if got["shop"] != [4]any{"grafana", int64(2), int64(2), true} || got["demo"][0] != "grafana" || got["demo"][3] != false {
		t.Errorf("rows = %v; want shop on Grafana alerts with its 2 entities that define alerts, both active, able to choose", got)
	}
	if c, _ := f.Meta.Custom.(map[string]any); c["alertsChoice"] != true {
		t.Errorf("meta = %v; want alertsChoice", c)
	}
	d.App = dstest.Settings(appdata.AppSettings{})
	r = query(t, d, `{"queryType":"modelStatus"}`)
	f = r.Frames[0]
	if got := col("Alerts source").At(0); got != "azure" {
		t.Errorf("default: shop's source = %v; want azure", got)
	}
}
