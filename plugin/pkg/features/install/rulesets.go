package install

import (
	"slices"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
)

// The rule sets (see rules.go): what the app writes for the datasources and the teams.

// EnrichedTeam is a team with a contact point: its enriched alerts' rule is made for it.
type EnrichedTeam struct {
	// ID is the Grafana team's ID, Name its name (the rule's title and the alerts' team label)
	ID, Name     string
	ContactPoint string
}

// Source is one source of a datasource (the datasource's modelSources): its key and display name.
type Source struct{ Key, Name string }

// Datasource is a datasource of the type: it gets an alerts rule for each of its sources and one errors rule, on the
// models it owns.
type Datasource struct {
	UID, Name string
	// Every is how often its rules check (its checkInterval setting)
	Every time.Duration
	// Sources are the sources it serves, each with an alerts rule of its own
	Sources []Source
}

// sameDatasources is whether two lists have the same datasources with the same intervals and sources.
func sameDatasources(a, b []Datasource) bool {
	return slices.EqualFunc(a, b, func(x, y Datasource) bool {
		return x.UID == y.UID && x.Name == y.Name && x.Every == y.Every && slices.Equal(x.Sources, y.Sources)
	})
}

// keepErrorsFiring is how long the errors rule keeps firing after its last failed read: five minutes, at least
// three checks.
func keepErrorsFiring(every time.Duration) time.Duration { return max(5*time.Minute, 3*every) }

// alertRules are the rule sets of the datasources (an alerts rule per source and one errors rule each) and one rule per team with a contact point on the
// first datasource; paused while the app's Notifications setting is off. A team whose ID makes the rule's UID too long
// has none. With several datasources each rule set asks for the models its datasource owns (the route), so no alert
// is raised twice.
func alertRules(datasources []Datasource, paused bool, teams []EnrichedTeam) []alertRule {
	query := func(ds Datasource, source, queryType, condition string, threshold float64, extra ...string) map[string]any {
		model := map[string]any{"refId": "A", "queryType": queryType,
			"datasource": map[string]string{"type": "azxmod-healthmodels-datasource", "uid": ds.UID}}
		if len(extra) == 2 {
			model[extra[0]] = extra[1]
		}
		if queryType == "firedAlerts" {
			// (set to false too: a stored rule that has the key from before is rewritten)
			model["owned"] = len(datasources) > 1
			if source != "" {
				model["source"] = source
			}
		}
		return map[string]any{
			"A": map[string]any{
				"queryType": queryType, "datasourceUID": ds.UID,
				"relativeTimeRange": map[string]any{"from": "10m", "to": "0s"},
				"model":             model,
			},
			"B": map[string]any{"source": true, "model": map[string]any{
				"refId": "B", "type": "threshold", "expression": "A",
				"datasource": map[string]string{"type": "__expr__", "uid": "__expr__"},
				"conditions": []any{map[string]any{"evaluator": map[string]any{"type": condition, "params": []any{threshold}}}},
			}},
		}
	}
	// Changes in a group are sent once per group interval: as often as the rule checks
	routing := func(every time.Duration, groupBy ...string) map[string]any {
		return map[string]any{"type": "SimplifiedRouting", "receiver": ids.CardContactPoint, "groupBy": groupBy,
			"groupWait": "10s", "groupInterval": every.String(), "repeatInterval": "24h"}
	}
	var rules []alertRule
	for _, ds := range datasources {
		every := ds.Every
		// The errors rule names the datasource only where there are several (and not on the provisioned one's, which
		// keeps its alerts' names: the title is the alertname label, so a changed title is another alert)
		suffix, summary := "", "Grafana can't read the Azure health models"
		errAnnotations := map[string]string{"summary": summary}
		errAnnotations["datasource"] = ""
		if len(datasources) > 1 {
			errAnnotations["datasource"] = ds.Name
			if ds.UID != ids.DatasourceUID {
				suffix = ": " + ds.Name
				errAnnotations["summary"] = summary + " (" + ds.Name + ")"
			}
		}
		// An alerts rule per source: a source that can't be read keeps its own alerts as they were (KeepLast), and the
		// other sources' rules go on. The title and the UID name the source.
		for _, src := range ds.Sources {
			title := "Health model alert: " + src.Name
			if len(datasources) > 1 && ds.UID != ids.DatasourceUID {
				title = "Health model alert: " + ds.Name + " / " + src.Name
			}
			uid := ids.AlertsRuleUIDOf(ds.UID, src.Key)
			rules = append(rules, alertRule{uid, map[string]any{
				"title": title, "trigger": map[string]any{"interval": every.String()}, "paused": paused,
				"expressions": query(ds, src.Key, "firedAlerts", "gt", 0), "noDataState": "KeepLast", "execErrState": "KeepLast",
				// Alerts resolve on the first evaluation that has no series for them: errors and no data keep the last state,
				// so only a read that worked and doesn't list the alert gets there (Grafana's default waits two)
				"missingSeriesEvalsToResolve": 1,
				"annotations":                 map[string]string{"summary": "{{ $labels.commitment }} in {{ $labels.model }} is {{ $labels.state }}"},
				"labels":                      map[string]string{ids.RuleLabel: uid},
				"notificationSettings":        routing(every, "alertname", "model_id", "entity"),
			}})
		}
		rules = append(rules,
			// Can Grafana read Azure? The same query over every source, with a condition that never holds: only its errors alert
			// (DatasourceError, the card's "can't read Azure"), and it resolves when the reads work again.
			alertRule{ids.ErrorsRuleUIDOf(ds.UID), map[string]any{
				"title": "Health models unreadable" + suffix, "trigger": map[string]any{"interval": every.String()}, "paused": paused,
				"expressions": query(ds, "", "firedAlerts", "lt", 0), "noDataState": "Ok", "execErrState": "Error",
				// Pending for at least two checks and a minute, so a single failed read (a throttled call) stays quiet.
				// A custom model not evaluated yet after a start answers firedAlerts with no data, not an error.
				"for": max(2*every, time.Minute).String(),
				// Firing for a while after the last failed read: a sign-in that works for one check in a few (some reads answer
				// from stored data) is one outage, not one recovery and one new error each. Grafana resolves it only after
				// this long without an error; the card's recovery line counts the outage up to its end.
				"keepFiringFor":        keepErrorsFiring(every).String(),
				"annotations":          errAnnotations,
				"notificationSettings": routing(every, "alertname", "datasource_uid"),
			}},
		)
	}
	host := datasources[0]
	every := host.Every
	for _, t := range teams {
		if t.ContactPoint == "" {
			continue
		}
		uid := ids.EnrichedRuleUIDOf(t.ID)
		if uid == "" {
			log.DefaultLogger.Warn("The team has no enriched alert rule: its ID makes the rule's UID longer than Grafana takes",
				"team", t.Name, "teamId", t.ID, "maxLength", ids.MaxRuleUIDLength)
			continue
		}
		rules = append(rules, alertRule{uid, map[string]any{
			"title": "AzX Health Models enriched: " + t.Name, "trigger": map[string]any{"interval": every.String()}, "paused": paused,
			"expressions": query(host, "", "openCards", "gt", 0, "team", t.ID), "noDataState": "Ok", "execErrState": "KeepLast", "for": "0s",
			"notificationSettings": map[string]any{"type": "SimplifiedRouting", "receiver": t.ContactPoint,
				"groupBy": []string{"alertname", "model", "commitment"}, "groupWait": "10s", "groupInterval": every.String(), "repeatInterval": "24h"},
			"labels": map[string]string{ids.EnrichedLabel: "true"},
			"annotations": map[string]string{
				// description: the next step when the team's cards don't reach Teams (notify/unreached.go); empty on a card
				"team": t.Name, "summary": `{{ index $labels "summary" }}`, "description": `{{ index $labels "next_step" }}`,
				"state":     `{{ index $labels "state" }}`,
				"image_url": `{{ index $labels "image_url" }}`, "model_url": `{{ index $labels "model_url" }}`,
				"entity_url": `{{ index $labels "entity_url" }}`,
			},
		}})
	}
	return rules
}
