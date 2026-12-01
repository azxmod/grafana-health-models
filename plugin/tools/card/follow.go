package main

// -follow <team>: make a Grafana team follow the model first (all entities, every state), so the test card also
// posts a Following copy to that team's channel, in the fake chat channel for manual checks. Done through the app's
// resource as the Grafana admin, the same one the team settings use; following again changes nothing.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const teamsPath = "/api/plugins/azxmod-healthmodels-app/resources/teams"

// mayFollow refuses to change who follows unless the Grafana posts to the fake chat channel (the local checkout's with
// GRAFANA_TEAMS_FAKE set, a worktree's), or -real says it may: a follow changes a real team's operations and its channel.
func (p *poster) mayFollow(o options) error {
	if p.fake || o.real {
		return nil
	}
	return errors.New("-follow and -unfollow change a team's subscription: only on a Grafana that posts to the fake chat channel (GRAFANA_TEAMS_FAKE in .env), or with -real")
}

// teamID finds a Grafana team by name or ID.
func (p *poster) teamID(team string) (string, error) {
	var rows []struct{ ID, Name string }
	if err := p.call(http.MethodGet, teamsPath, nil, &rows); err != nil {
		return "", fmt.Errorf("listing the teams: %w", err)
	}
	for _, r := range rows {
		if strings.EqualFold(r.Name, team) || r.ID == team {
			return r.ID, nil
		}
	}
	return "", fmt.Errorf("no Grafana team %q", team)
}

// stopFollowing ends the named team's follow of the poster's model.
func (p *poster) stopFollowing(team string) error {
	id, err := p.teamID(team)
	if err != nil {
		return err
	}
	body := map[string]any{"modelId": p.modelID, "subscription": nil}
	if err := p.call(http.MethodPut, teamsPath+"/"+url.PathEscape(id)+"/follow", body, nil); err != nil {
		return fmt.Errorf("%s stops following %s: %w", team, p.modelID, err)
	}
	fmt.Fprintf(p.log, "%s no longer follows %s\n", team, p.modelID)
	return nil
}

// follow makes the named team follow the poster's model with the filter.
func (p *poster) follow(team, filter string) error {
	id, err := p.teamID(team)
	if err != nil {
		return err
	}
	body := map[string]any{"modelId": p.modelID, "subscription": map[string]any{"all": true, "filter": filter}}
	if err := p.call(http.MethodPut, teamsPath+"/"+url.PathEscape(id)+"/follow", body, nil); err != nil {
		return fmt.Errorf("%s follows %s: %w", team, p.modelID, err)
	}
	fmt.Fprintf(p.log, "%s follows %s (%s)\n", team, p.modelID, filter)
	return nil
}

func (p *poster) call(method, path string, in, out any) error {
	var r io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, p.url+path, r)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", p.auth)
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("HTTP %d: %.300s", resp.StatusCode, b)
	}
	if out != nil {
		return json.Unmarshal(b, out)
	}
	return nil
}
