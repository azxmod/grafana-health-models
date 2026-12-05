package alerts

import (
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
)

// ds is the alert views over env.
func ds(env core.Env) *Views { return New(&env, nil) }

func query(t *testing.T, d *Views, json string) backend.DataResponse {
	t.Helper()
	return dstest.Query(t, d.Handlers(), json)
}

// allAlerts is the settings of a shop with the defaults.
func allAlerts() dstest.Settings { return dstest.Settings(appdata.AppSettings{}) }
