package app

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/platform/settings"
)

// The Grafana address setting is checked when the app's settings are read; a refused one is reported on the
// Configuration page (connectionStatus.GrafanaURL) and fails the calls to Grafana.
func TestParseConnectionsChecksTheGrafanaURL(t *testing.T) {
	if c := settings.Parse([]byte(`{"grafanaUrl":" http://localhost:3000/ "}`), nil); c.GrafanaURL != "http://localhost:3000" || c.GrafanaURLErr != nil {
		t.Errorf("a valid address = %q, %v", c.GrafanaURL, c.GrafanaURLErr)
	}
	if c := settings.Parse([]byte(`{}`), nil); c.GrafanaURL != "" || c.GrafanaURLErr != nil {
		t.Errorf("no address = %q, %v", c.GrafanaURL, c.GrafanaURLErr)
	}
	if c := settings.Parse([]byte(`{"grafanaUrl":"http://u:p@evil.example/"}`), nil); c.GrafanaURLErr == nil || c.GrafanaURL != "" {
		t.Errorf("an address with a password = %q, %v; want it refused", c.GrafanaURL, c.GrafanaURLErr)
	}
}
