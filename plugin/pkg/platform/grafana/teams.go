package grafana

import (
	"context"
	"fmt"
	"net/http"
)

// Team is a Grafana team as the app reads it (teams:read).
type Team struct {
	ID   int64  `json:"id"`
	UID  string `json:"uid"`
	Name string `json:"name"`
}

// TeamMember is one member of a team; Admin is the team admin permission (Grafana's members API answers 4).
type TeamMember struct {
	UserID int64  `json:"userId"`
	Login  string `json:"login"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Admin  bool   `json:"admin"`
}

// teamAdminPermission is the members API's permission of a team admin (0 is a member).
const teamAdminPermission = 4

// teamsPerPage is the page size of the team search (a variable for the tests).
var teamsPerPage = 1000

// maxTeamPages stops a search that never ends.
const maxTeamPages = 1000

// Teams are all the organization's teams, read page by page (teams:read). A list that is short of the total Grafana
// reports is an error, never a shorter list: the app forgets teams that are not in it.
func (c *Client) Teams(ctx context.Context) ([]Team, error) {
	var all []Team
	for page := 1; page <= maxTeamPages; page++ {
		var r struct {
			Teams      []Team `json:"teams"`
			TotalCount int    `json:"totalCount"`
		}
		if err := c.Do(ctx, http.MethodGet, fmt.Sprintf("/api/teams/search?perpage=%d&page=%d", teamsPerPage, page), nil, &r); err != nil {
			return nil, fmt.Errorf("reading Grafana's teams: %w", err)
		}
		all = append(all, r.Teams...)
		if len(r.Teams) == 0 || len(all) >= r.TotalCount {
			if len(all) < r.TotalCount {
				return nil, fmt.Errorf("reading Grafana's teams: got %d of %d", len(all), r.TotalCount)
			}
			return all, nil
		}
	}
	return nil, fmt.Errorf("reading Grafana's teams: more than %d pages", maxTeamPages)
}

// TeamMembers are the team's members and which of them are its admins (teams.permissions:read).
func (c *Client) TeamMembers(ctx context.Context, id int64) ([]TeamMember, error) {
	var rows []struct {
		UserID     int64  `json:"userId"`
		Login      string `json:"login"`
		Name       string `json:"name"`
		Email      string `json:"email"`
		Permission int    `json:"permission"`
	}
	if err := c.Do(ctx, http.MethodGet, fmt.Sprintf("/api/teams/%d/members", id), nil, &rows); err != nil {
		return nil, fmt.Errorf("reading team %d's members: %w", id, err)
	}
	out := make([]TeamMember, 0, len(rows))
	for _, r := range rows {
		out = append(out, TeamMember{UserID: r.UserID, Login: r.Login, Name: r.Name, Email: r.Email, Admin: r.Permission == teamAdminPermission})
	}
	return out, nil
}
