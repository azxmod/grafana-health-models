package promsources

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

type fakeGrafana struct {
	list string
	err  error
}

func (f fakeGrafana) Do(_ context.Context, _, path string, _, out any) error {
	if f.err != nil {
		return f.err
	}
	if path != "/api/datasources" {
		return errors.New("unexpected path " + path)
	}
	return json.Unmarshal([]byte(f.list), out)
}

func get(c Lister, u *backend.User) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	Register(mux, c)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/prometheus-datasources", nil).WithContext(backend.WithUser(context.Background(), u))
	mux.ServeHTTP(w, r)
	return w
}

var datasource = &backend.User{Login: "sa-1-extsvc-azxmod-healthmodels-datasource"}

// The addresses are datasource settings: only the datasource's service account reads them.
func TestOnlyTheDatasourceReads(t *testing.T) {
	c := fakeGrafana{list: `[]`}
	for _, u := range []*backend.User{nil, {Login: "viewer", Role: "Viewer", Email: "v@example.com"},
		{Login: "editor", Role: "Editor", Email: "e@example.com"}, {Login: "admin", Role: "Admin", Email: "a@example.com"}} {
		if w := get(c, u); w.Code != http.StatusForbidden {
			t.Errorf("as %+v: %d, want 403", u, w.Code)
		}
	}
	if w := get(c, datasource); w.Code != http.StatusOK {
		t.Errorf("as the datasource: %d, want 200", w.Code)
	}
}

func TestListsPrometheusDatasourcesOnly(t *testing.T) {
	c := fakeGrafana{list: `[{"uid":"p","name":"Prom","type":"prometheus","url":"https://x"},` +
		`{"uid":"l","name":"Loki","type":"loki","url":"http://l"},{"uid":"q","name":"Prom 2","type":"prometheus","url":""}]`}
	w := get(c, datasource)
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, `"uid":"p"`) || !strings.Contains(body, `"uid":"q"`) || strings.Contains(body, `"uid":"l"`) {
		t.Errorf("%d %s; want the two Prometheus datasources", w.Code, body)
	}
	if w := get(fakeGrafana{err: errors.New("down")}, datasource); w.Code != http.StatusBadGateway {
		t.Errorf("a failing read: %d, want 502", w.Code)
	}
}
