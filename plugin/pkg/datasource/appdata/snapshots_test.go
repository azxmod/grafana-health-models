package appdata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/config"
)

// A snapshot is read from the app as the service account, kept a few seconds (a missing one too), and a 404 is "none
// stored", not an error.
func TestSnapshotsReadTheAppsResource(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer token" || r.URL.Path != "/api/plugins/azxmod-healthmodels-app/resources/snapshot" {
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		if r.URL.Query().Get("model") == "missing" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"body":{"entities":[]},"readAt":"2026-11-21T09:00:00Z"}`))
	}))
	defer srv.Close()
	ctx := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{backend.AppURL: srv.URL, backend.AppClientSecret: "token"}))
	s := &Snapshots{HTTP: srv.Client()}

	got, ok, err := s.Snapshot(ctx, "model", "m")
	if err != nil || !ok || string(got.Body) != `{"entities":[]}` || got.ReadAt.Year() != 2026 {
		t.Fatalf("snapshot = %+v, %v, %v", got, ok, err)
	}
	if _, ok, err := s.Snapshot(ctx, "model", "missing"); ok || err != nil {
		t.Errorf("missing = %v, %v; want none, no error", ok, err)
	}
	before := calls
	_, _, _ = s.Snapshot(ctx, "model", "m")
	_, _, _ = s.Snapshot(ctx, "model", "missing")
	if calls != before {
		t.Errorf("%d more calls within the TTL; want none", calls-before)
	}
}

// A failed read is remembered for a while, so queries don't each wait for an app that is down.
func TestSnapshotsRememberAFailure(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, "no database", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	ctx := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{backend.AppURL: srv.URL, backend.AppClientSecret: "token"}))
	s := &Snapshots{HTTP: srv.Client()}
	for range 3 {
		if _, _, err := s.Snapshot(ctx, "model", "m"); err == nil {
			t.Fatal("want the app's error")
		}
	}
	if calls != 1 {
		t.Errorf("%d calls for 3 reads; want the failure reused", calls)
	}
}
