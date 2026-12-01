package grafana

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
)

// The datasource's setting jsonData checkInterval (src/datasource/types.ts) sets how often the alert rules check
// Azure and the watcher looks at its open cards.
var checkIntervals = map[string]time.Duration{"10s": 10 * time.Second, "30s": 30 * time.Second, "1m": time.Minute, "5m": 5 * time.Minute}

// Intervals are how often the alert rules check and the watcher looks at the open cards (Check).
type Intervals struct{ Check time.Duration }

// DefaultIntervals are the intervals of a datasource that sets none.
func DefaultIntervals() Intervals { return Intervals{Check: 30 * time.Second} }

// ParseIntervals reads the datasource's setting; none or an unknown one gives the default.
func ParseIntervals(check string) Intervals {
	iv := DefaultIntervals()
	if d, ok := checkIntervals[check]; ok {
		iv.Check = d
	}
	return iv
}

// Intervals reads the provisioned datasource's Intervals (the app's service account has datasources:read).
func (c *Client) Intervals(ctx context.Context) (Intervals, error) {
	return c.IntervalsOf(ctx, ids.DatasourceUID)
}

// IntervalsOf reads the Intervals of the datasource with this UID.
func (c *Client) IntervalsOf(ctx context.Context, uid string) (Intervals, error) {
	var ds struct {
		JSONData struct {
			CheckInterval string `json:"checkInterval"`
		} `json:"jsonData"`
	}
	if err := c.Do(ctx, http.MethodGet, "/api/datasources/uid/"+uid, nil, &ds); err != nil {
		return Intervals{}, fmt.Errorf("the datasource's settings: %w", err)
	}
	return ParseIntervals(ds.JSONData.CheckInterval), nil
}
