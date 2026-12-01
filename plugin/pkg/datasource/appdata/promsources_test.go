package appdata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/config"
)

func promCtx(url string) context.Context {
	return config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{
		backend.AppURL:          url,
		backend.AppClientSecret: "token",
	}))
}

// The list is reused for its TTL, a failure for its own shorter one (queries don't each wait for an app that is
// down), a non-200 answer is a failure, and callers at once share one call.
func TestPrometheusSourcesCache(t *testing.T) {
	var calls atomic.Int32
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/api/plugins/"+AppID+"/resources/prometheus-datasources" || r.Header.Get("Authorization") != "Bearer token" {
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		if status != http.StatusOK {
			http.Error(w, "boom", status)
			return
		}
		_, _ = w.Write([]byte(`{"datasources":[{"uid":"amw","name":"Shop","url":"https://x"}]}`))
	}))
	defer srv.Close()
	ctx := promCtx(srv.URL)
	p := &PrometheusSources{HTTP: srv.Client()}

	for range 3 {
		list, err := p.PrometheusDatasources(ctx)
		if err != nil || len(list) != 1 || list[0].UID != "amw" || list[0].URL != "https://x" {
			t.Fatalf("list %+v, %v", list, err)
		}
	}
	if calls.Load() != 1 {
		t.Errorf("%d calls for 3 reads within the TTL; want 1", calls.Load())
	}

	// After the TTL it asks again; a 500 is an error, remembered for the failed TTL
	p.mu.Lock()
	p.at = time.Now().Add(-promSourcesTTL - time.Second)
	p.mu.Unlock()
	status = http.StatusInternalServerError
	if _, err := p.PrometheusDatasources(ctx); err == nil {
		t.Fatal("a 500: want an error")
	}
	before := calls.Load()
	if _, err := p.PrometheusDatasources(ctx); err == nil || calls.Load() != before {
		t.Errorf("second read of a failure: %v after %d calls; want the remembered error without a call", err, calls.Load()-before)
	}
	p.mu.Lock()
	p.at = time.Now().Add(-promSourcesFailedTTL - time.Second)
	p.mu.Unlock()
	status = http.StatusOK
	if list, err := p.PrometheusDatasources(ctx); err != nil || len(list) != 1 {
		t.Errorf("after the failed TTL: %+v, %v; want the list again", list, err)
	}
}
