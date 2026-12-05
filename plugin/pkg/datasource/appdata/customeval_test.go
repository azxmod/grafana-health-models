package appdata

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/config"

	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
)

func customClient(t *testing.T, h http.HandlerFunc) (*CustomEvaluations, context.Context) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	ctx := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{
		backend.AppURL: srv.URL + "/", backend.AppClientSecret: "token"}))
	return &CustomEvaluations{HTTP: srv.Client()}, ctx
}

func TestCustomEvaluationsClient(t *testing.T) {
	calls := 0
	n, ctx := customClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer token" || r.URL.Path != "/api/plugins/azxmod-healthmodels-app/resources/custom/states" {
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"web":{"state":"Unhealthy","changed":"2026-10-01T12:00:00Z"}}`))
	})
	st, err := n.States(ctx, "shop")
	if err != nil || st["web"].State != "Unhealthy" {
		t.Fatalf("States = %v, %v", st, err)
	}
	if _, err = n.States(ctx, "shop"); err != nil || calls != 1 {
		t.Errorf("the second read within the TTL: %v after %d calls", err, calls)
	}
}

func TestCustomEvaluationsClientErrors(t *testing.T) {
	mentions := func(sub string) func(error) bool {
		return func(err error) bool {
			return err != nil && !errors.Is(err, custom.ErrNotReady) && strings.Contains(err.Error(), sub)
		}
	}
	for name, c := range map[string]struct {
		status int
		body   string
		check  func(error) bool
	}{
		"not ready":   {http.StatusConflict, "not yet", func(err error) bool { return errors.Is(err, custom.ErrNotReady) }},
		"unavailable": {http.StatusServiceUnavailable, "no custom models", mentions("503")},
		"failed":      {http.StatusBadGateway, "annotations down", mentions("annotations down")},
		"bad JSON":    {http.StatusOK, "{not json", mentions("")},
	} {
		n, ctx := customClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		})
		if _, err := n.States(ctx, "shop"); !c.check(err) {
			t.Errorf("%s: States err = %v", name, err)
		}
		now := time.Now()
		if _, _, _, err := n.EntityHistory(ctx, "shop", "web", now.Add(-time.Hour), now); !c.check(err) {
			t.Errorf("%s: EntityHistory err = %v", name, err)
		}
		if _, err := n.SignalHistory(ctx, "shop", "web", "latency", now.Add(-time.Hour), now); !c.check(err) {
			t.Errorf("%s: SignalHistory err = %v", name, err)
		}
	}
	// No service account token
	n := &CustomEvaluations{HTTP: http.DefaultClient}
	noToken := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{backend.AppURL: "http://x"}))
	if _, err := n.States(noToken, "shop"); err == nil {
		t.Error("no token: want an error")
	}
}
