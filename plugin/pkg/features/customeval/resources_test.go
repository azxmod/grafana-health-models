package customeval

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/evaluator"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

func TestCustomAnnotationsResource(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		_, _ = w.Write([]byte(`[{"time":1000,"text":"Deployed","tags":["azx-model:shop","azx-entity:web"]}]`))
	}))
	defer srv.Close()
	mux := http.NewServeMux()
	RegisterAnnotations(mux, grafana.NewClient(srv.URL, "t", srv.Client()))
	q := url.Values{"model": {"shop"}, "entity": {"web"}, "from": {"2026-10-01T00:00:00Z"}, "to": {"2026-10-02T00:00:00Z"}}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/custom/annotations?"+q.Encode(), nil))
	var list []custom.GrafanaAnnotation
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || w.Code != 200 || len(list) != 1 || list[0].Text != "Deployed" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if tags := got["tags"]; len(tags) != 2 || tags[0] != "azx-model:shop" || tags[1] != "azx-entity:web" || got.Get("from") != "1790812800000" {
		t.Errorf("asked Grafana for %v", got)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/custom/annotations?model=shop", nil))
	if w.Code != http.StatusBadRequest {
		t.Errorf("incomplete request = %d", w.Code)
	}
}

func TestCustomStatesNotReadyIs409(t *testing.T) {
	dir := t.TempDir()
	writeModel(t, dir)
	ev := evaluator.NewEvaluator(custom.New(dir), nil, nil)
	mux := http.NewServeMux()
	Register(mux, ev)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/custom/states?model=shop", nil))
	if w.Code != http.StatusConflict {
		t.Errorf("status = %d", w.Code)
	}
}
