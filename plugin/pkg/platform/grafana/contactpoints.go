package grafana

import (
	"context"
	"fmt"
	"net/http"
	"slices"
)

// ContactPointNames are the names of Grafana's contact points, sorted, each once (the provisioning API lists a
// contact point with several integrations once per integration). It reads them with the app's service account
// (alert.notifications.receivers:read), for the team drawer's picker: a team admin can't list them themselves.
func (c *Client) ContactPointNames(ctx context.Context) ([]string, error) {
	var rows []struct {
		Name string `json:"name"`
	}
	if err := c.Do(ctx, http.MethodGet, "/api/v1/provisioning/contact-points", nil, &rows); err != nil {
		return nil, fmt.Errorf("reading Grafana's contact points: %w", err)
	}
	names := []string{}
	for _, r := range rows {
		if r.Name != "" {
			names = append(names, r.Name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}
