package incidents

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// maxNumbered is how many incidents one request asks the app to number (the app's limit).
const maxNumbered = 1000

type numberRequest struct {
	Model     string         `json:"model"`
	Incidents []numberTarget `json:"incidents"`
}

type numberTarget struct {
	Entity string `json:"entity"`
	Fired  int64  `json:"fired"`
}

// NumberRows gives every row that has no number the one the app makes for it (resource POST timeline/numbers): one
// request for the list, only for the rows in it, so an incident no card was ever posted for (no team receives it, notifications
// off, before the plugin ran) has a number as well. The same key always has the same number. An app that doesn't
// answer leaves the rows as they are.
func NumberRows(ctx context.Context, client *http.Client, grafana appdata.Endpoint, model string, rows []healthmodels.Alert) ([]healthmodels.Alert, error) {
	if model == "" || client == nil {
		return rows, nil
	}
	req := numberRequest{Model: model}
	var at []int
	for i, a := range rows {
		entity := entityOf(a)
		if a.Incident > 0 || entity == "" || a.Fired.IsZero() || len(at) >= maxNumbered {
			continue
		}
		req.Incidents = append(req.Incidents, numberTarget{Entity: entity, Fired: a.Fired.UnixMilli()})
		at = append(at, i)
	}
	if len(at) == 0 {
		return rows, nil
	}
	base, token, err := grafana.GrafanaAccess(ctx)
	if err != nil {
		return rows, err
	}
	body, _ := json.Marshal(req)
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/plugins/"+appdata.AppID+"/resources/timeline/numbers", bytes.NewReader(body))
	if err != nil {
		return rows, err
	}
	hr.Header.Set("Authorization", "Bearer "+token)
	hr.Header.Set("Content-Type", "application/json")
	res, err := client.Do(hr)
	if err != nil {
		return rows, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if res.StatusCode != http.StatusOK {
		return rows, fmt.Errorf("the plugin answered %s: %s", res.Status, strings.TrimSpace(string(b)))
	}
	var numbers []int64
	if err := json.Unmarshal(b, &numbers); err != nil || len(numbers) != len(at) {
		return rows, fmt.Errorf("the plugin's numbers don't match the request: %v", err)
	}
	for j, i := range at {
		rows[i].Incident = numbers[j]
	}
	return rows, nil
}

// Assign gives each alert the number of the incident row it falls in (same entity, fired from the row's start, less the
// gap, to its end, plus the gap), for the Firing list, whose rows are alerts and not incidents. Alerts that fall in no
// row keep their number.
func Assign(alerts, rows []healthmodels.Alert) []healthmodels.Alert {
	byEntity := map[string][]healthmodels.Alert{}
	for _, r := range rows {
		if r.Incident == 0 {
			continue
		}
		for _, name := range []string{r.Entity, r.EntityName} {
			if name != "" {
				k := strings.ToLower(name)
				byEntity[k] = append(byEntity[k], r)
			}
		}
	}
	for i, a := range alerts {
	find:
		for _, name := range []string{entityOf(a), a.Entity} {
			for _, r := range byEntity[strings.ToLower(name)] {
				if !a.Fired.Before(r.Fired.Add(-incidentGap)) && !a.Fired.After(endOf(r).Add(incidentGap)) {
					alerts[i].Incident = r.Incident
					break find
				}
			}
		}
	}
	return alerts
}
