package alerts

import (
	"context"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core/incidents"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// numbered gives the alerts firing now the number of the incident they belong to: the incident rows of all the alerts
// read are numbered (the app makes the number of one it never numbered), and each firing alert takes its row's. An app
// that doesn't answer leaves them without.
func (d *Views) numbered(ctx context.Context, model string, firing, all []healthmodels.Alert, from, to time.Time) []healthmodels.Alert {
	if model == "" || d.AppHTTP == nil || len(firing) == 0 {
		return firing
	}
	rows := d.historyRows(ctx, model, all, from, to)
	return incidents.Assign(firing, d.numberRows(ctx, model, rows))
}

// numberRows numbers the rows that have no number, one request for the list.
func (d *Views) numberRows(ctx context.Context, model string, rows []healthmodels.Alert) []healthmodels.Alert {
	out, err := incidents.NumberRows(ctx, d.AppHTTP, d.Grafana, model, rows)
	if err != nil {
		log.DefaultLogger.Debug("The app can't number the incidents; the rows go without", "error", err)
	}
	return out
}

// historyRows are the alerts as one row per incident (incidents.Rows).
func (d *Views) historyRows(ctx context.Context, model string, alerts []healthmodels.Alert, from, to time.Time) []healthmodels.Alert {
	return incidents.Rows(ctx, d.AppHTTP, d.Grafana, model, alerts, from, to)
}
