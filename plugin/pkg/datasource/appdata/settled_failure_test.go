package appdata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/config"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Only an app that didn't answer switches the store off: a call with no Grafana token, a body that doesn't decode and a
// refused request (4xx) don't; a 5xx and a refused connection do.
func TestSettledSwitchesOffOnlyForAnAppThatFailed(t *testing.T) {
	status, body := http.StatusOK, `{"windows":[]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	good := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{backend.AppURL: srv.URL, backend.AppClientSecret: "token"}))
	noToken := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{backend.AppURL: srv.URL}))
	key := healthmodels.SettledKey{Source: "azure", Kind: "k"}
	read := func(ctx context.Context, s *Settled) error {
		_, err := s.Settled(ctx, key, time.Now(), time.Now())
		return err
	}
	for _, c := range []struct {
		name         string
		status       int
		body         string
		ctx          context.Context
		down         bool
		wantFailures bool
	}{
		{"no token", http.StatusOK, `{"windows":[]}`, noToken, false, true},
		{"bad body", http.StatusOK, `not json`, good, false, true},
		{"a 4xx", http.StatusBadRequest, `no`, good, false, true},
		{"a 5xx", http.StatusServiceUnavailable, `no`, good, true, true},
	} {
		status, body = c.status, c.body
		s := &Settled{HTTP: srv.Client()}
		err := read(c.ctx, s)
		if (err != nil) != c.wantFailures || s.down() != c.down {
			t.Errorf("%s: err %v, switched off %v; want switched off %v", c.name, err, s.down(), c.down)
		}
	}
	status, body = http.StatusOK, `{"windows":[]}`
	s := &Settled{HTTP: srv.Client(), Grafana: Endpoint{URL: "http://127.0.0.1:1"}}
	if err := read(good, s); err == nil || !s.down() {
		t.Errorf("a refused connection: err %v, switched off %v; want both", err, s.down())
	}
}
