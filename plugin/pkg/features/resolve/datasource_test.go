package resolve

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// datasource is a fake Grafana answering the datasource's queries by their type: the JSON of each result.
func datasource(t *testing.T, answers map[string]string) *grafana.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/datasources" {
			_, _ = w.Write([]byte(`[{"uid":"azxmod-healthmodels-datasource","type":"azxmod-healthmodels-datasource"}]`))
			return
		}
		b, _ := io.ReadAll(r.Body)
		var body struct {
			Queries []struct {
				QueryType string `json:"queryType"`
				ModelID   string `json:"modelId"`
			} `json:"queries"`
		}
		_ = json.Unmarshal(b, &body)
		a, ok := answers[body.Queries[0].QueryType]
		if !ok && body.Queries[0].QueryType == "modelList" {
			a, ok = listed, true // the route of a model is drawn from the model list
		}
		if !ok {
			t.Errorf("unexpected query %s", b)
		}
		_, _ = w.Write([]byte(`{"results":{"A":` + a + `}}`))
	}))
	t.Cleanup(srv.Close)
	return grafana.NewClient(srv.URL, "sa", srv.Client())
}

// fired is the datasource's FiredReader over the fake Grafana.
func fired(t *testing.T, answers map[string]string) FiredReader {
	c := datasource(t, answers)
	return DatasourceFired(c, dsroute.New(c))
}

const (
	listed  = `{"frames":[{"schema":{"name":"options","fields":[{"name":"text"},{"name":"value"}]},"data":{"values":[["shop"],["/m/shop"]]}}]}`
	partial = `{"frames":[{"schema":{"name":"options","meta":{"custom":{"partial":true}},"fields":[{"name":"text"},{"name":"value"}]},"data":{"values":[["demo"],["custom/demo"]]}}]}`
	empty   = `{"frames":[{"schema":{"name":"options","fields":[{"name":"text"},{"name":"value"}]},"data":{"values":[[],[]]}}]}`
	failed  = `{"error":"throttled"}`
)

func TestDatasourceFired(t *testing.T) {
	const series = `{"frames":[{"schema":{"fields":[{"name":"Alert","labels":{"model_id":"/m/shop","entity":"checkout"}}]},"data":{"values":[[1]]}}]}`
	const zero = `{"frames":[{"schema":{"fields":[{"name":"Alert","labels":{}}]},"data":{"values":[[0]]}}]}`
	for name, tc := range map[string]struct {
		fired, list            string
		wantAlerts             int
		wantAnswered, wantGone bool
		wantErr                bool
	}{
		"an alert is listed":             {fired: series, wantAlerts: 1, wantAnswered: true},
		"nothing fired (a series at 0)":  {fired: zero, wantAnswered: true},
		"no frames: a source not ready":  {fired: `{"frames":[]}`},
		"failed, the model not listed":   {fired: failed, list: empty, wantAnswered: true, wantGone: true},
		"failed, the model is listed":    {fired: failed, list: listed, wantErr: true},
		"failed, the list is partial":    {fired: failed, list: partial, wantErr: true},
		"failed, the list fails too":     {fired: failed, list: failed, wantErr: true},
		"failed, the list has no frames": {fired: failed, list: `{"frames":[]}`, wantErr: true},
	} {
		answers := map[string]string{"firedAlerts": tc.fired}
		if tc.list != "" {
			answers["modelList"] = tc.list
		}
		alerts, answered, gone, err := fired(t, answers)(context.Background(), "/m/shop")
		if len(alerts) != tc.wantAlerts || answered != tc.wantAnswered || gone != tc.wantGone || (err != nil) != tc.wantErr {
			t.Errorf("%s: %d alerts, answered %v, gone %v, err %v; want %d, %v, %v, error %v", name, len(alerts), answered, gone, err,
				tc.wantAlerts, tc.wantAnswered, tc.wantGone, tc.wantErr)
		}
		if tc.wantAlerts == 1 && alerts[0]["entity"] != "checkout" {
			t.Errorf("%s: labels %v", name, alerts[0])
		}
	}

	// A read of every model has no model to be gone
	if _, _, gone, err := fired(t, map[string]string{"firedAlerts": failed})(context.Background(), ""); gone || err == nil {
		t.Errorf("every model, failed: gone %v, err %v; want the error", gone, err)
	}
	// No service account: nothing can be read
	if _, _, _, err := DatasourceFired(nil, nil)(context.Background(), "/m/shop"); err == nil || !strings.Contains(err.Error(), "no Grafana access") {
		t.Errorf("no client: err %v", err)
	}
}
