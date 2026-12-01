package appdata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/config"
)

func TestAppSettingsReader(t *testing.T) {
	settingsCalls, opsCalls := 0, 0
	ops := `{"operations":{"models":{"/m":{"alertsSource":"grafana"}},"x":1}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" {
			http.Error(w, "unexpected request", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/plugins/azxmod-healthmodels-app/settings":
			settingsCalls++
			// Operations left in jsonData are not read: the state file has them
			_, _ = w.Write([]byte(`{"jsonData":{"azureMonitorDatasource":"azm"}}`))
		case "/api/plugins/azxmod-healthmodels-app/resources/operations":
			opsCalls++ // also what creates the app's instance
			_, _ = w.Write([]byte(ops))
		default:
			http.Error(w, "unexpected request", http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	ctx := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{
		backend.AppURL:          srv.URL + "/",
		backend.AppClientSecret: "token",
	}))

	r := &SettingsReader{HTTP: srv.Client()}
	s, err := r.Get(ctx)
	if err != nil || s.AlertsSourceOf("/m") != "grafana" || !s.NotificationsOnFor("/m") || s.AzureMonitorDatasource != "azm" {
		t.Fatalf("get = %+v, %v; want the operations and the settings' Azure Monitor datasource", s, err)
	}
	ops = `{"operations":{}}`
	if _, _ = r.Get(ctx); settingsCalls != 1 || opsCalls != 1 {
		t.Errorf("second get within the TTL took %d and %d calls; want 1 of each", settingsCalls, opsCalls)
	}

	// Unset means notifications on; a refused read is an error, not a default
	if s, err = (&SettingsReader{HTTP: srv.Client()}).Get(ctx); err != nil || !s.NotificationsOnFor("/m") {
		t.Errorf("unset = %+v, %v; want notifications on", s, err)
	}
	denied := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{
		backend.AppURL:          srv.URL,
		backend.AppClientSecret: "other",
	}))
	if _, err = (&SettingsReader{HTTP: srv.Client()}).Get(denied); err == nil {
		t.Error("refused read: want an error")
	}
}

// Each datasource instance has its own address: a second one without the setting doesn't change the first, and a
// refused setting refuses every call.
func TestEndpointsArePerInstance(t *testing.T) {
	ctx := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{
		backend.AppURL:          "https://public.example/",
		backend.AppClientSecret: "token",
	}))
	internal, public := NewEndpoint("http://localhost:3000/"), NewEndpoint("")
	for e, want := range map[*Endpoint]string{&internal: "http://localhost:3000", &public: "https://public.example"} {
		if base, _, err := e.GrafanaAccess(ctx); err != nil || base != want {
			t.Errorf("base = %q, %v; want %q", base, err, want)
		}
	}
	bad := NewEndpoint("http://user:pw@host/")
	if bad.Err == nil {
		t.Fatal("a URL with user info should be refused")
	}
	if _, _, err := bad.GrafanaAccess(ctx); err == nil {
		t.Error("a refused setting must fail the call, not fall back to Grafana's own address")
	}
}
