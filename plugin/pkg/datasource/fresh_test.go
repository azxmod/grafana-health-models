package datasource

import (
	"context"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// A graph query with `fresh` from the app reaches its handler with a context that asks the sources for their own
// current states. Anyone else's, and any other query type, doesn't: a dashboard must not read every model live.
func TestFreshQueryMarksTheContextForTheAppsGraphOnly(t *testing.T) {
	app := &backend.User{Login: "sa-1-extsvc-azxmod-healthmodels-app"}
	for name, tc := range map[string]struct {
		user *backend.User
		json string
		want bool
	}{
		"the app's graph":                 {app, `{"queryType":"graph","modelId":"m","fresh":true}`, true},
		"the app's graph, fresh as text":  {app, `{"queryType":"graph","modelId":"m","fresh":"true"}`, true},
		"the app's graph without it":      {app, `{"queryType":"graph","modelId":"m"}`, false},
		"the app's other query":           {app, `{"queryType":"modelStatus","modelId":"m","fresh":true}`, false},
		"a person's graph":                {&backend.User{Login: "admin"}, `{"queryType":"graph","modelId":"m","fresh":true}`, false},
		"another service account":         {&backend.User{Login: "sa-1-ci"}, `{"queryType":"graph","modelId":"m","fresh":true}`, false},
		"a person named like the account": {&backend.User{Login: "x-extsvc-azxmod-healthmodels-app"}, `{"queryType":"graph","modelId":"m","fresh":true}`, false},
		"no user":                         {nil, `{"queryType":"graph","modelId":"m","fresh":true}`, false},
	} {
		d := ds(core.Env{})
		var got bool
		h := func(ctx context.Context, _ core.Query, _ backend.DataQuery) (data.Frames, error) {
			got = healthmodels.IsFresh(ctx)
			return nil, nil
		}
		d.handlers["graph"], d.handlers["modelStatus"] = h, h
		d.query(backend.WithUser(context.Background(), tc.user), backend.DataQuery{RefID: "A", JSON: []byte(tc.json)})
		if got != tc.want {
			t.Errorf("%s: fresh context = %v, want %v", name, got, tc.want)
		}
	}
}
