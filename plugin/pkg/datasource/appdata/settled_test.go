package appdata

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/config"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Settled windows are read and written through the app's resource as the service account, with the key as the resource
// names it, and a failing app is not asked again for a moment.
func TestSettledReadsAndWritesTheAppsResource(t *testing.T) {
	var putBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" || r.URL.Path != "/api/plugins/azxmod-healthmodels-app/resources/settled" {
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		if r.Method == http.MethodPut {
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &putBody)
			_, _ = w.Write([]byte(`{"stored":1}`))
			return
		}
		if r.URL.Query().Get("model") != "/m" || r.URL.Query().Get("kind") != "signal-history" || r.URL.Query().Get("version") != "v" {
			http.Error(w, "the key is wrong: "+r.URL.RawQuery, http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"windows":[{"start":"2026-11-01T00:00:00Z","end":"2026-11-01T12:00:00Z","body":[{"a":1}]}]}`))
	}))
	defer srv.Close()
	ctx := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{backend.AppURL: srv.URL, backend.AppClientSecret: "token"}))
	s := &Settled{HTTP: srv.Client()}
	key := healthmodels.SettledKey{Source: "azure", Model: "/m", Entity: "web", Signal: "s", Kind: "signal-history", Version: "v"}
	t0 := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

	ws, err := s.Settled(ctx, key, t0, t0.Add(24*time.Hour))
	if err != nil || len(ws) != 1 || string(ws[0].Body) != `[{"a":1}]` || !ws[0].End.Equal(t0.Add(12*time.Hour)) {
		t.Fatalf("windows = %+v, %v", ws, err)
	}
	if err := s.Settle(ctx, key, ws); err != nil {
		t.Fatal(err)
	}
	if k, _ := putBody["key"].(map[string]any); k["model"] != "/m" || k["signal"] != "s" || len(putBody["windows"].([]any)) != 1 {
		t.Errorf("PUT body = %v", putBody)
	}
}

func TestSettledRemembersAFailure(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, "no database", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	ctx := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{backend.AppURL: srv.URL, backend.AppClientSecret: "token"}))
	s := &Settled{HTTP: srv.Client()}
	for range 3 {
		if _, err := s.Settled(ctx, healthmodels.SettledKey{Source: "azure", Kind: "k"}, time.Now(), time.Now()); err == nil {
			t.Fatal("want the app's error")
		}
	}
	if calls != 1 {
		t.Errorf("%d calls for three reads of a failing app, want 1", calls)
	}
}

// A caller that gives up, or a request the app refuses, doesn't switch the store off.
func TestSettledBacksOffOnlyForTheApp(t *testing.T) {
	status := http.StatusBadRequest
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, "no", status)
	}))
	defer srv.Close()
	ctx := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{backend.AppURL: srv.URL, backend.AppClientSecret: "token"}))
	s := &Settled{HTTP: srv.Client()}
	key := healthmodels.SettledKey{Source: "azure", Kind: "k"}
	for range 3 {
		_, _ = s.Settled(ctx, key, time.Now(), time.Now())
	}
	if calls != 3 {
		t.Errorf("%d calls for three reads refused with a 4xx, want 3", calls)
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	_, _ = s.Settled(gone, key, time.Now(), time.Now())
	late, cancel2 := context.WithDeadline(ctx, time.Now().Add(-time.Second))
	defer cancel2()
	_, _ = s.Settled(late, key, time.Now(), time.Now())
	before := calls
	_, _ = s.Settled(ctx, key, time.Now(), time.Now())
	if calls != before+1 {
		t.Errorf("a canceled or late caller switched the store off")
	}
	status = http.StatusBadGateway
	_, _ = s.Settled(ctx, key, time.Now(), time.Now())
	n := calls
	_, _ = s.Settled(ctx, key, time.Now(), time.Now())
	if calls != n {
		t.Errorf("a 5xx should switch the store off for a while")
	}
}
