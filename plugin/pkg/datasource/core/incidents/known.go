package incidents

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Known is an incident the app's alert events tell of (resource GET timeline/incidents): the same incident the alert's
// timeline shows. Ended is milliseconds, 0 when no event ended it.
type Known struct {
	Entity   string `json:"entity"`
	Fired    int64  `json:"fired"`
	Ended    int64  `json:"ended"`
	State    string `json:"state"`
	Severity string `json:"severity"`
	// Number is the incident's running number, 0 when it has none
	Number int64 `json:"number"`
	// Ending is how it ended (Incident.Ending in features/timeline), "" while it is open
	Ending string `json:"ending"`
	// NumberOnly is an incident that has a number and no events: it tells no start, end or state, only the number to put
	// on the row of that entity and start (Fill)
	NumberOnly bool `json:"numberOnly"`
	// Cause is what the card said made it fire; "" when the events carry none
	Cause string `json:"cause"`
}

// Read asks the app for the model's incidents that began in the range, widened by a margin (an alert's fired time and
// its card's open time differ by moments).
func Read(ctx context.Context, client *http.Client, grafana appdata.Endpoint, model string, from, to time.Time) ([]Known, error) {
	base, token, err := grafana.GrafanaAccess(ctx)
	if err != nil {
		return nil, err
	}
	q := url.Values{"model": {model}, "from": {from.Add(-time.Hour).UTC().Format(time.RFC3339Nano)}, "to": {to.Add(time.Hour).UTC().Format(time.RFC3339Nano)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/plugins/"+appdata.AppID+"/resources/timeline/incidents?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the plugin answered %s: %s", res.Status, strings.TrimSpace(string(b)))
	}
	var out []Known
	return out, json.Unmarshal(b, &out)
}

// ByKnown is the rows of the alerts that fall in a known incident (same entity, fired within it), one per incident,
// and the others merged by the gap (Merge). A row has the incident's start, its worst state and that state's severity, and the id, name and
// description of the member alert about that state. It ends when every member alert is resolved, at the incident's end
// (its events') or else the last member's; while one still fires it is open, whatever one team's Resolve ended.
func ByKnown(alerts []healthmodels.Alert, known []Known) []healthmodels.Alert {
	var numbers []Known
	known = slices.DeleteFunc(slices.Clone(known), func(k Known) bool {
		if k.NumberOnly {
			numbers = append(numbers, k)
		}
		return k.NumberOnly
	})
	members, rest := place(alerts, known)
	var out []healthmodels.Alert
	for i, in := range known {
		if len(members[i]) > 0 {
			out = append(out, in.row(members[i]))
		}
	}
	out = append(out, Merge(rest)...)
	healthmodels.SortAlerts(out)
	return Fill(out, numbers)
}

// Fill puts the number of a number-only incident on the row of the same entity and start (whole seconds, as the
// incident's key is) that has none.
func Fill(rows []healthmodels.Alert, numbers []Known) []healthmodels.Alert {
	if len(numbers) == 0 {
		return rows
	}
	byKey := map[string]int64{}
	for _, k := range numbers {
		byKey[rowKey(k.Entity, time.UnixMilli(k.Fired))] = k.Number
	}
	for i, r := range rows {
		if r.Incident == 0 {
			rows[i].Incident = byKey[rowKey(entityOf(r), r.Fired)]
		}
	}
	return rows
}

// rowKey is the key of an incident row: the entity without case, the start in whole seconds.
func rowKey(entity string, fired time.Time) string {
	return fmt.Sprintf("%s|%d", strings.ToLower(entity), fired.Unix())
}

// entityOf is the entity's name as the incident's key spells it: the alert's entity label, else its entity.
func entityOf(a healthmodels.Alert) string { return cmp.Or(a.EntityName, a.Entity) }

// place sorts the alerts into the known incidents they fall in (same entity, fired within it); the others are rest.
func place(alerts []healthmodels.Alert, known []Known) (members [][]healthmodels.Alert, rest []healthmodels.Alert) {
	byEntity := map[string][]int{}
	for i, in := range known {
		k := strings.ToLower(in.Entity)
		byEntity[k] = append(byEntity[k], i)
	}
	members = make([][]healthmodels.Alert, len(known))
	for _, a := range alerts {
		placed := false
		for _, name := range []string{cmp.Or(a.Entity, a.EntityName), a.EntityName} {
			for _, i := range byEntity[strings.ToLower(name)] {
				if known[i].holds(a) {
					members[i] = append(members[i], a)
					placed = true
					break
				}
			}
			if placed {
				break
			}
		}
		if !placed {
			rest = append(rest, a)
		}
	}
	return members, rest
}

// row is the incident's row from its member alerts.
func (in Known) row(members []healthmodels.Alert) healthmodels.Alert {
	worst := members[0]
	firing := false
	var last time.Time
	for _, a := range members {
		if stateRank(a) > stateRank(worst) {
			worst = a
		}
		if a.Resolved == nil {
			firing = true
		} else if a.Resolved.After(last) {
			last = *a.Resolved
		}
	}
	if in.State != "" {
		for _, a := range members {
			if core.AlertState(a.SourceCreatedID) == in.State {
				worst = a
				break
			}
		}
	}
	row := worst
	row.Incident = in.Number
	row.Fired = time.UnixMilli(in.Fired).UTC()
	if in.Severity != "" {
		row.Severity = in.Severity // the severity the events say the worst state carried
	}
	if in.Cause != "" {
		row.Description = in.Cause // as the card says it, not the alert's own text
	}
	switch {
	case firing:
		row.Resolved, row.Condition = nil, "Fired"
	default:
		if in.Ended != 0 {
			last = time.UnixMilli(in.Ended).UTC()
		}
		row.Resolved, row.Condition = &last, "Resolved"
		row.Ending = in.Ending
	}
	return row
}

// holds is whether the alert fired within the incident: from its start to its end, any time while it has none.
func (in Known) holds(a healthmodels.Alert) bool {
	end := farFuture
	if in.Ended != 0 {
		end = time.UnixMilli(in.Ended).Add(incidentGap)
	}
	return !a.Fired.Before(time.UnixMilli(in.Fired).Add(-incidentGap)) && !a.Fired.After(end)
}
