package incidents

import (
	"slices"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// incidentGap is how long between one alert of an entity ending and the next one starting still counts as one
// incident: a source raises the next severity (Degraded to Unhealthy and back) a moment after it closes the last.
const incidentGap = 2 * time.Minute

// Merge is the alerts of a range as one row per incident, the stretch an entity stayed bad: alerts of one entity
// that overlap or follow each other within incidentGap are one, which began when the first fired and ended when the
// last was resolved (open while one is). It shows the worst state it reached, with the severity and description of that state's alert, not
// the one it recovered from, and the newest first, as the alerts are.
func Merge(alerts []healthmodels.Alert) []healthmodels.Alert {
	byEntity := map[string][]healthmodels.Alert{}
	var order []string
	for _, a := range alerts {
		k := strings.ToLower(a.Entity + "|" + a.EntityName)
		if _, ok := byEntity[k]; !ok {
			order = append(order, k)
		}
		byEntity[k] = append(byEntity[k], a)
	}
	var out []healthmodels.Alert
	for _, k := range order {
		list := byEntity[k]
		slices.SortStableFunc(list, func(a, b healthmodels.Alert) int { return a.Fired.Compare(b.Fired) })
		cur := list[0]
		end := endOf(cur)
		for _, a := range list[1:] {
			if a.Fired.After(end.Add(incidentGap)) {
				out = append(out, cur)
				cur, end = a, endOf(a)
				continue
			}
			cur, end = join(cur, a), laterOf(end, endOf(a))
			if cur.Resolved != nil {
				r := end
				cur.Resolved = &r
			}
		}
		out = append(out, cur)
	}
	healthmodels.SortAlerts(out)
	return out
}

// farFuture is the end of an alert that is still open.
var farFuture = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

func endOf(a healthmodels.Alert) time.Time {
	if a.Resolved == nil {
		return farFuture
	}
	return *a.Resolved
}

func laterOf(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// join is the incident of a (the earlier) and b: a's start, the alert of the worse state with its severity, description, name and state, open
// while either is.
func join(a, b healthmodels.Alert) healthmodels.Alert {
	out := a
	if stateRank(b) > stateRank(a) {
		out.Severity, out.Description, out.Name, out.SourceCreatedID, out.ID, out.State = b.Severity, b.Description, b.Name, b.SourceCreatedID, b.ID, b.State
	}
	if a.Resolved == nil || b.Resolved == nil {
		out.Resolved, out.Condition = nil, "Fired"
	} else {
		out.Condition = b.Condition
	}
	return out
}

// stateRank orders the alerts by the health state they are about, Unhealthy before Degraded: the state decides which is
// the worst, never the severity, which is the user's to set (Unhealthy may be Sev3).
func stateRank(a healthmodels.Alert) int {
	return map[string]int{"Unhealthy": 3, "Degraded": 2, "Unknown": 1}[core.AlertState(a.SourceCreatedID)]
}
