package grafana

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// QueryFrames keeps what the callers read besides the columns: a numeric series' labels (firedAlerts), and meta.custom's
// partial flag (modelList), whatever shape other frames' meta.custom has.
func TestQueryFramesReadsLabelsAndPartial(t *testing.T) {
	const answer = `{"results":{"A":{"frames":[
		{"schema":{"name":"","fields":[{"name":"Alert","labels":{"model_id":"/m/shop","entity":"checkout"}}]},"data":{"values":[[1]]}},
		{"schema":{"name":"options","meta":{"custom":{"partial":true}},"fields":[{"name":"text"},{"name":"value"}]},"data":{"values":[["shop"],["/m/shop"]]}},
		{"schema":{"name":"other","meta":{"custom":["not","an","object"]},"fields":[{"name":"id"}]},"data":{"values":[["a"]]}},
		{"schema":{"name":"zero","fields":[{"name":"Alert","labels":{}}]},"data":{"values":[[0]]}}]}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(answer)) }))
	defer srv.Close()
	frames, err := NewClient(srv.URL, "sa", srv.Client()).QueryFrames(context.Background(), map[string]any{"queryType": "firedAlerts"})
	if err != nil || len(frames) != 4 {
		t.Fatalf("QueryFrames = %d frames, %v", len(frames), err)
	}
	if l := frames[0].Labels; l["model_id"] != "/m/shop" || l["entity"] != "checkout" || frames[0].Partial {
		t.Errorf("series frame: labels %v, partial %v", l, frames[0].Partial)
	}
	if !frames[1].Partial || frames[1].Str("value", 0) != "/m/shop" || frames[1].Labels != nil {
		t.Errorf("partial frame: %+v", frames[1])
	}
	if frames[2].Partial || frames[2].Str("id", 0) != "a" {
		t.Errorf("a frame whose meta.custom is an array: %+v", frames[2])
	}
	if frames[3].Labels != nil {
		t.Errorf("a series at 0 has no labels, got %v", frames[3].Labels)
	}
}
