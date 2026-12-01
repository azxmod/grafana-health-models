package grafana

import (
	"context"
	"fmt"
	"net/http"
)

// CreateTeam makes a team of that name (teams:create) and returns it. Grafana answers 409 when the name is taken (a
// team of that name made meanwhile). Grafana 13 does not add a service account that creates a team to its members
// (checked: the new team has no members), so there is nothing to take out again.
func (c *Client) CreateTeam(ctx context.Context, name string) (Team, error) {
	var made struct {
		TeamID int64  `json:"teamId"`
		UID    string `json:"uid"`
	}
	if err := c.Do(ctx, http.MethodPost, "/api/teams", map[string]string{"name": name}, &made); err != nil {
		return Team{}, fmt.Errorf("creating the team %q: %w", name, err)
	}
	return Team{ID: made.TeamID, UID: made.UID, Name: name}, nil
}
