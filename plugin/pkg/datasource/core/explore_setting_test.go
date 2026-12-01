package core

import (
	"context"
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

type appWithAzureMonitor string

func (a appWithAzureMonitor) Get(context.Context) (appdata.AppSettings, error) {
	return appdata.AppSettings{AzureMonitorDatasource: string(a)}, nil
}

// The datasource's own Azure Monitor setting links the signals; the app plugin's, saved before it moved, still does
// when the datasource has none.
func TestExploreUsesTheDatasourcesSettingFirst(t *testing.T) {
	var e healthmodels.Entity
	var dq backend.DataQuery
	for name, c := range map[string]struct {
		env  Env
		want string
	}{
		"none":            {Env{}, ""},
		"datasource":      {Env{AzureMonitor: "ds"}, "ds"},
		"app only":        {Env{App: appWithAzureMonitor("app")}, "app"},
		"datasource wins": {Env{AzureMonitor: "ds", App: appWithAzureMonitor("app")}, "ds"},
		"app has none":    {Env{App: appWithAzureMonitor("")}, ""},
	} {
		link := c.env.Explore(context.Background(), "", &e, dq)
		if (link != nil) != (c.want != "") {
			t.Errorf("%s: link %v, want uid %q", name, link != nil, c.want)
			continue
		}
		if link != nil {
			if _, u := link(healthmodels.Signal{}); u != "" && !strings.Contains(u, c.want) {
				t.Errorf("%s: %q lacks %q", name, u, c.want)
			}
		}
	}
}
