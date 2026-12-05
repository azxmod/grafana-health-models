package settled

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
)

var t0 = time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

func serve(t *testing.T) func(user *backend.User, method, target, body string) *httptest.ResponseRecorder {
	d := dbtest.DB(t)
	mux := http.NewServeMux()
	Register(mux, func() (*db.DB, error) { return d, nil }, func() time.Time { return t0 })
	return func(u *backend.User, method, target, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, target, strings.NewReader(body)).WithContext(backend.WithUser(context.Background(), u))
		mux.ServeHTTP(w, r)
		return w
	}
}

var datasource = &backend.User{Login: "sa-1-extsvc-azxmod-healthmodels-datasource"}

func TestOnlyTheDatasourceReadsAndWrites(t *testing.T) {
	do := serve(t)
	for _, u := range []*backend.User{nil, {Login: "viewer", Role: "Viewer", Email: "v@example.com"}, {Login: "admin", Role: "Admin"}} {
		if w := do(u, http.MethodGet, "/settled?from="+t0.Format(time.RFC3339)+"&to="+t0.Format(time.RFC3339), ""); w.Code != http.StatusForbidden {
			t.Errorf("GET as %+v: %d, want 403", u, w.Code)
		}
		if w := do(u, http.MethodPut, "/settled", "{}"); w.Code != http.StatusForbidden {
			t.Errorf("PUT as %+v: %d, want 403", u, w.Code)
		}
	}
}

func TestPutThenGet(t *testing.T) {
	do := serve(t)
	put := `{"key":{"source":"azure","model":"/M","entity":"web","signal":"s","kind":"signal-history"},"windows":[` +
		`{"start":"2026-11-01T00:00:00Z","end":"2026-11-01T12:00:00Z","body":[{"a":1}]}]}`
	if w := do(datasource, http.MethodPut, "/settled", put); w.Code != http.StatusOK {
		t.Fatalf("PUT: %d %s", w.Code, w.Body)
	}
	q := url.Values{"source": {"azure"}, "model": {"/m"}, "entity": {"WEB"}, "signal": {"s"}, "kind": {"signal-history"},
		"from": {"2026-11-01T00:00:00Z"}, "to": {"2026-11-02T00:00:00Z"}}
	w := do(datasource, http.MethodGet, "/settled?"+q.Encode(), "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `[{"a":1}]`) {
		t.Fatalf("GET: %d %s", w.Code, w.Body)
	}
	q.Set("version", "other")
	if w := do(datasource, http.MethodGet, "/settled?"+q.Encode(), ""); !strings.Contains(w.Body.String(), `"windows":[]`) {
		t.Errorf("another version should start fresh: %s", w.Body)
	}
	if w := do(datasource, http.MethodPut, "/settled", `{"key":{"source":"","kind":""},"windows":[]}`); w.Code != http.StatusBadRequest {
		t.Errorf("a key without a source: %d, want 400", w.Code)
	}
}
