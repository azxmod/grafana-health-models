package incidents

import (
	"context"
	"net/http"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Rows are the alerts as one row per incident, the definition every count and list of alerts of a time range uses (the
// History view, the alert counts, the graph's bells): the app's events tell the incident where it has them, the rest
// are merged by the gap between them. An app that doesn't answer (client nil, or an error, logged at debug as every
// query would say it) leaves the gap merge alone.
func Rows(ctx context.Context, client *http.Client, grafana appdata.Endpoint, model string, alerts []healthmodels.Alert, from, to time.Time) []healthmodels.Alert {
	if len(alerts) == 0 {
		return alerts
	}
	if model == "" || client == nil {
		return Merge(alerts)
	}
	known, err := Read(ctx, client, grafana, model, from, to)
	if err != nil {
		log.DefaultLogger.Debug("The app's incidents can't be read; merging the alerts by their times", "error", err)
		return Merge(alerts)
	}
	return ByKnown(alerts, known)
}
