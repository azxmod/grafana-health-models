package appdata

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
	"github.com/grafana/grafana-plugin-sdk-go/config"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"
	"github.com/azxmod/grafana-health-models/pkg/grafanaurl"
)

const (
	// AppID is the app this datasource is nested in; its settings (jsonData) hold the alerting choices.
	AppID = "azxmod-healthmodels-app"
	// appSettingsTTL is how long the app's settings are reused; a saved change reaches the alert rule after it.
	appSettingsTTL = time.Minute
)

// Endpoint is the address a datasource instance calls Grafana at: its grafanaUrl setting (the same value as the
// app's), checked by grafanaurl.Parse. Grafana's public URL may not be reachable from Grafana's own host. An empty
// URL is Grafana's own address; a setting that isn't a valid address is Err, and every call refuses with it. Each
// datasource instance has its own, and its readers carry it.
type Endpoint struct {
	URL string
	Err error
}

// NewEndpoint reads the grafanaUrl setting; an invalid one is logged and refused.
func NewEndpoint(setting string) Endpoint {
	u, err := grafanaurl.Parse(setting)
	if err != nil {
		log.DefaultLogger.Error("The datasource's Grafana address is refused; its calls to the app fail until it is fixed", "error", err)
		return Endpoint{Err: err}
	}
	if u != "" {
		log.DefaultLogger.Info("The datasource calls Grafana at the address of its settings", "host", hostOf(u))
	}
	return Endpoint{URL: u}
}

func hostOf(u string) string {
	if p, err := url.Parse(u); err == nil {
		return p.Host
	}
	return ""
}

// GrafanaAccess is Grafana's URL and the datasource's managed service account's token, from the request context.
func (e Endpoint) GrafanaAccess(ctx context.Context) (base, token string, err error) {
	if e.Err != nil {
		return "", "", e.Err
	}
	cfg := config.GrafanaConfigFromContext(ctx)
	base = e.URL
	if base == "" {
		if base, err = cfg.AppURL(); err != nil {
			return "", "", fmt.Errorf("Grafana's URL: %w", err)
		}
	}
	token, err = cfg.PluginAppClientSecret()
	if err != nil || token == "" {
		return "", "", fmt.Errorf("no service account token (enable the externalServiceAccounts feature toggle and auth.managed_service_accounts_enabled)")
	}
	return strings.TrimRight(base, "/"), token, nil
}

func normalizeAlertsSource(v string) string {
	if strings.EqualFold(strings.TrimSpace(v), healthmodels.AlertFromGrafana) {
		return healthmodels.AlertFromGrafana
	}
	return healthmodels.AlertFromAzure
}

// CatalogChanges are one resource type catalog's changes in the app's operations (the rows that differ from the
// shipped ones; for custom, all its rows).
type CatalogChanges struct {
	Types []resourcetypes.Type `json:"types"`
}

// TypeSet is the effective resource type catalogs (the shipped rows with the organization's changes on top), for
// resourcetypes.Lookup.
func (s AppSettings) TypeSet() resourcetypes.Set {
	changes := map[string][]resourcetypes.Type{}
	for name, c := range s.Catalogs {
		changes[name] = c.Types
	}
	return resourcetypes.Build(changes)
}

// SettingsReader reads the app plugin's settings (jsonData) and its operations (the app's resource GET
// /operations, from its state) through Grafana's API, as the datasource's managed service account (plugin.json
// "iam": plugins.app:access): nested plugins don't get the app's settings, and alert rules run without a browser.
type SettingsReader struct {
	HTTP    *http.Client
	Grafana Endpoint

	mu   sync.Mutex
	at   time.Time
	last AppSettings
}

func (r *SettingsReader) Get(ctx context.Context) (AppSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.at.IsZero() && time.Since(r.at) < appSettingsTTL {
		return r.last, nil
	}
	// GrafanaAccess only reads the endpoint and the request's context, so read asking again for each call costs nothing;
	// this one fails early in the settings' own words
	if _, _, err := r.Grafana.GrafanaAccess(ctx); err != nil {
		return AppSettings{}, fmt.Errorf("reading the plugin's settings: %w", err)
	}
	var settings struct {
		JSONData AppSettings `json:"jsonData"`
	}
	if err := r.read(ctx, "/api/plugins/"+AppID+"/settings", &settings); err != nil {
		return AppSettings{}, fmt.Errorf("reading the plugin's settings: %w", err)
	}
	// The operations: the request also wakes the app, so Grafana creates its instance (it only starts, and watches
	// its open cards, on its first request; after a restart nobody may open Grafana). The alert rule reads them every
	// minute, so this follows them.
	var ops struct {
		Operations AppSettings `json:"operations"`
	}
	if err := r.read(ctx, Resource("operations"), &ops); err != nil {
		return AppSettings{}, fmt.Errorf("reading the plugin's operations: %w", err)
	}
	s := ops.Operations
	s.AzureMonitorDatasource = settings.JSONData.AzureMonitorDatasource
	s.NestingDepth = healthmodels.ParseNestingDepth(settings.JSONData.NestingDepthSetting)
	r.at, r.last = time.Now(), s
	return s, nil
}

// read GETs a Grafana API path as the service account into out.
func (r *SettingsReader) read(ctx context.Context, path string, out any) error {
	return getJSON{HTTP: r.HTTP, Grafana: r.Grafana, Path: path, Limit: 8 << 20, Who: "Grafana"}.get(ctx, out)
}
