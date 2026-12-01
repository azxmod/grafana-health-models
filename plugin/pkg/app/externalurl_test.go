package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
)

// Every resource request carries Grafana's own address (root_url) as the notifier's external URL, so cards link to
// Grafana whatever the posted payload says; without Grafana's configuration the request carries none.
func TestResourceRequestsCarryGrafanasAddress(t *testing.T) {
	var got string
	h := externalURL(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = notify.ExternalURL(r.Context()) }))
	ctx := backend.WithGrafanaConfig(context.Background(), backend.NewGrafanaCfg(map[string]string{backend.AppURL: "https://grafana.example.com/"}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/notify", nil).WithContext(ctx))
	if got != "https://grafana.example.com/" {
		t.Errorf("external URL %q, want Grafana's root_url", got)
	}
	got = "unset"
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/notify", nil))
	if got != "" {
		t.Errorf("without Grafana's configuration: %q, want none", got)
	}
}
