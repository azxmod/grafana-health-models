package history

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

type liveSource struct {
	dstest.Source
	q healthmodels.SignalDataQuery
}

func (s liveSource) DataQuery(context.Context, string, healthmodels.Entity, healthmodels.Signal) (healthmodels.SignalDataQuery, error) {
	return s.q, nil
}

// A signal charted through a datasource next to its recorded values hands the row the datasource and query; one
// without a datasource, the note; any other signal's frame is untouched.
func TestWithLive(t *testing.T) {
	run := func(q healthmodels.SignalDataQuery) *data.Frame {
		d := New(&core.Env{Sources: healthmodels.Sources{liveSource{dstest.Source{Prefix: "m/", Model: "shop"}, q}}})
		f := data.NewFrame("p95")
		f.Meta = &data.FrameMeta{Custom: map[string]any{"rules": 1}}
		d.withLive(context.Background(), "m/shop", healthmodels.Entity{}, &healthmodels.Signal{Name: "p95"}, f)
		return f
	}
	custom := func(f *data.Frame) map[string]any {
		c, _ := f.Meta.Custom.(map[string]any)
		return c
	}

	f := run(healthmodels.SignalDataQuery{Datasource: &healthmodels.DatasourceRef{Type: "prometheus", UID: "amw"},
		Query: json.RawMessage(`{"expr":"up"}`), Recorded: true})
	out, _ := json.Marshal(custom(f)["live"])
	if string(out) != `{"datasource":{"type":"prometheus","uid":"amw"},"query":{"expr":"up"}}` || custom(f)["rules"] != 1 {
		t.Errorf("live = %s, custom %v; want the datasource and query, the other keys kept", out, custom(f))
	}

	f = run(healthmodels.SignalDataQuery{Reads: true, Info: "no Prometheus datasource"})
	if custom(f)["liveNote"] != "no Prometheus datasource" || custom(f)["live"] != nil {
		t.Errorf("custom %v; want the note only", custom(f))
	}

	// A custom model's signal on its own datasource is not charted next to recorded values: untouched
	f = run(healthmodels.SignalDataQuery{Datasource: &healthmodels.DatasourceRef{UID: "p"}, Query: json.RawMessage(`{}`)})
	if len(custom(f)) != 1 {
		t.Errorf("custom %v; want it untouched", custom(f))
	}
}
