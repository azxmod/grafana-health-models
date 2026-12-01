package grafana

import (
	"context"
	"fmt"
	"net/http"
)

// OrgUser is a user of the organization as the app reads it (org.users:read).
type OrgUser struct {
	ID    int64  `json:"userId"`
	Login string `json:"login"`
	Email string `json:"email"`
}

// OrgUsers are the organization's users.
func (c *Client) OrgUsers(ctx context.Context) ([]OrgUser, error) {
	var out []OrgUser
	if err := c.Do(ctx, http.MethodGet, "/api/org/users", nil, &out); err != nil {
		return nil, fmt.Errorf("reading Grafana's users: %w", err)
	}
	return out, nil
}

// AddTeamMember makes the user a member of the team (teams.permissions:write).
func (c *Client) AddTeamMember(ctx context.Context, team, user int64) error {
	if err := c.Do(ctx, http.MethodPost, fmt.Sprintf("/api/teams/%d/members", team), map[string]int64{"userId": user}, nil); err != nil {
		return fmt.Errorf("adding user %d to team %d: %w", user, team, err)
	}
	return nil
}

// RemoveTeamMember takes the user out of the team (teams.permissions:write); a user who is not a member is not an error.
func (c *Client) RemoveTeamMember(ctx context.Context, team, user int64) error {
	err := c.Do(ctx, http.MethodDelete, fmt.Sprintf("/api/teams/%d/members/%d", team, user), nil, nil)
	if err != nil && err != ErrNotFound {
		return fmt.Errorf("removing user %d from team %d: %w", user, team, err)
	}
	return nil
}
