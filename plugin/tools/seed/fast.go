package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// fastOptions are the flags of the fast mode.
type fastOptions struct {
	on    bool
	days  int
	tag   string
	clear bool
}

const fastPath = "seed/fast"

// runFast writes (or with -clear takes back) the past data through the app's seed resource, which stores it with the
// plugin's own packages: no Teams post, nothing in Azure. Only a Grafana whose ini has dev_seed = true serves the resource
// (the local stack's does, a deployed one never): any other answers 404, which the error says.
func runFast(ctx context.Context, c *client, out *printer, o fastOptions, dryRun bool, now time.Time) error {
	err := runFastCall(ctx, c, out, o, dryRun, now)
	if err != nil && strings.Contains(err.Error(), "HTTP 404") {
		return errors.New("this Grafana has no seed resource: only one whose ini sets dev_seed = true in [plugin.azxmod-healthmodels-app] (stack/grafana/grafana.ini) has it")
	}
	return err
}

func runFastCall(ctx context.Context, c *client, out *printer, o fastOptions, dryRun bool, now time.Time) error {
	q := url.Values{}
	var res struct {
		Tags, Skipped                                        []string
		Alerts, Events, Transitions, Signals, Windows, Cards int
	}
	if o.clear {
		if o.tag != "" {
			q.Set("tag", o.tag)
		}
		if dryRun {
			out.say("clear", "would take back "+tagText(o.tag))
			return nil
		}
		if err := c.resource(ctx, http.MethodDelete, fastPath+"?"+q.Encode(), nil, nil, &res); err != nil {
			return err
		}
		out.say("cleared", fmt.Sprintf("%d alerts, %d health changes, %d signal changes, %d windows, %d cards", res.Alerts, res.Transitions, res.Signals, res.Windows, res.Cards))
		return nil
	}
	teamID, err := ownerTeam(ctx, c)
	if err != nil {
		return err
	}
	plan := fastPlan(now, o.days, o.tag, teamID)
	if dryRun {
		out.say("plan", fmt.Sprintf("%d alerts, %d health changes, %d signal changes, %d windows, %d cards over %d days", len(plan.Alerts), len(plan.Transitions), len(plan.Signals), len(plan.Windows), len(plan.Cards), o.days))
		return nil
	}
	if err := c.resource(ctx, http.MethodPost, fastPath, plan, nil, &res); err != nil {
		return err
	}
	out.say("seeded", fmt.Sprintf("%d alerts with %d events, %d health changes, %d signal changes, %d windows, %d cards (run %q, last %d days)", res.Alerts, res.Events, res.Transitions, res.Signals, res.Windows, res.Cards, o.tag, o.days))
	for _, s := range res.Skipped {
		out.say("skipped", s)
	}
	return nil
}

func tagText(tag string) string {
	if tag == "" {
		return "every fast run"
	}
	return "the fast run " + tag
}

// ownerTeam is the ID of the team that owns the model (fastOwner), "" when the Grafana has no such team.
func ownerTeam(ctx context.Context, c *client) (string, error) {
	var teams []struct{ ID, Name string }
	if err := c.resource(ctx, http.MethodGet, "teams", nil, nil, &teams); err != nil {
		return "", err
	}
	for _, t := range teams {
		if t.Name == fastOwner {
			return t.ID, nil
		}
	}
	return "", nil
}
