package timeline

import (
	"cmp"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// Incident is one alert as its events tell it: the stretch from the card's open time (Fired, the timeline's incident)
// to its end, the worst state it reached with the severity that state's alert carried. The History view lists it in place of the alerts Azure raised
// within it.
type Incident struct {
	Entity string `json:"entity"`
	// Fired is when the incident began, in milliseconds; Ended when it recovered, was resolved or closed (0: open)
	Fired int64 `json:"fired"`
	Ended int64 `json:"ended"`
	// State is the worst health state it reached, Severity the one that state's alert carried ("" when the events carry none)
	State    string `json:"state"`
	Severity string `json:"severity"`
	// Number is the incident's running number (0: the plugin never numbered it)
	Number int64 `json:"number,omitempty"`
	// NumberOnly marks an incident that has a number but no events (nothing was posted for it): the number alone, so the
	// datasource doesn't ask for it again; State and the times are not known
	NumberOnly bool `json:"numberOnly,omitempty"`
	// Ending is how it ended, by the event that did: "recovered", "resolved" (manually), or the why of a card closed for a
	// reason ("paused", "removed", "off", "gone", "noalert", "aged"; "closed" when the event has none); "" while it is open
	Ending string `json:"ending,omitempty"`
	// Cause is what the card said made it fire (card.CauseOf, kept in the opening event), of the worst state it reached
	Cause string `json:"cause,omitempty"`
}

var stateRank = map[string]int{"Unknown": 1, "Degraded": 2, "Unhealthy": 3}

// incidentsOf are the incidents the events tell of, newest first: one per entity and fired time.
func incidentsOf(events []db.AlertEvent) []Incident {
	type key struct {
		entity string
		fired  int64
	}
	byKey := map[key]*Incident{}
	var order []key
	for _, e := range events {
		k := key{strings.ToLower(e.Entity), e.Fired.UnixMilli()}
		in, ok := byKey[k]
		if !ok {
			in = &Incident{Entity: e.Entity, Fired: k.fired}
			byKey[k] = in
			order = append(order, k)
		}
		var d map[string]any
		_ = json.Unmarshal([]byte(e.Detail), &d)
		str := func(name string) string { s, _ := d[name].(string); return s }
		switch alertevents.Kind(e.Kind) {
		case alertevents.Fired:
			in.worse(str("state"), str("severity"), str("cause"))
			in.Ended, in.Ending = 0, ""
		case alertevents.Back, alertevents.Flapping:
			in.worse(str("state"), str("severity"), str("cause"))
			in.Ended, in.Ending = 0, ""
		case alertevents.State:
			in.worse(str("to"), str("toSeverity"), "")
			in.Ended, in.Ending = 0, "" // (a card that recovered and opened again under the same fired time is the one incident)
		case alertevents.Recovered, alertevents.Closed, alertevents.Resolved:
			in.Ended = e.At.UnixMilli()
			in.Ending = endingOf(alertevents.Kind(e.Kind), str("why"))
		}
	}
	out := make([]Incident, 0, len(order))
	for _, k := range order {
		out = append(out, *byKey[k])
	}
	slices.SortStableFunc(out, func(a, b Incident) int { return int(b.Fired - a.Fired) })
	return out
}

// endingOf names how an event ended the incident (Incident.Ending).
func endingOf(kind alertevents.Kind, why string) string {
	switch kind {
	case alertevents.Recovered:
		return "recovered"
	case alertevents.Resolved:
		return "resolved"
	}
	return cmp.Or(why, "closed")
}

// worse keeps the state when it is worse than the incident's so far, with the severity that state's alert carried: the
// state decides, never the severity (the user sets those, Unhealthy may be Sev3).
func (in *Incident) worse(state, severity, cause string) {
	if stateRank[state] > stateRank[in.State] {
		in.State, in.Severity = state, severity
		if cause != "" {
			in.Cause = cause
		}
	} else if in.Cause == "" {
		in.Cause = cause
	}
}

// HandleIncidents is GET timeline/incidents?model=&from=&to= (RFC 3339): the model's incidents that began in the range,
// as the events tell them, for the datasource's alerts query (the History view). Everyone who can read the Alerts page
// reads it.
func (t *Timeline) HandleIncidents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	from, err1 := time.Parse(time.RFC3339Nano, q.Get("from"))
	to, err2 := time.Parse(time.RFC3339Nano, q.Get("to"))
	if q.Get("model") == "" || err1 != nil || err2 != nil {
		reply.Fail(w, http.StatusBadRequest, "Name the model and the range (from and to, RFC 3339).")
		return
	}
	d, err := t.Store.H()
	if err != nil {
		reply.Fail(w, http.StatusServiceUnavailable, "No database: "+err.Error())
		return
	}
	events, err := d.AlertEventsFiredIn(r.Context(), q.Get("model"), from, to)
	if err != nil {
		reply.Fail(w, http.StatusServiceUnavailable, "No database: "+err.Error())
		return
	}
	out := incidentsOf(events)
	numbers, err := d.IncidentsFiredIn(r.Context(), q.Get("model"), from, to)
	if err != nil {
		reply.Fail(w, http.StatusServiceUnavailable, "No database: "+err.Error())
		return
	}
	byKey := map[string]int64{}
	for _, in := range numbers {
		byKey[numberKey(in.Entity, in.Fired.UnixMilli())] = in.Number
	}
	seen := map[string]bool{}
	for i := range out {
		k := numberKey(out[i].Entity, out[i].Fired)
		out[i].Number = byKey[k]
		seen[k] = true
	}
	// The numbered incidents no event tells of (nothing was posted): their numbers, for the datasource to put on its rows
	for _, in := range numbers {
		if k := numberKey(in.Entity, in.Fired.UnixMilli()); !seen[k] {
			out = append(out, Incident{Entity: in.Entity, Fired: in.Fired.UnixMilli(), Number: in.Number, NumberOnly: true})
		}
	}
	reply.SendJSON(w, http.StatusOK, out)
}

func numberKey(entity string, fired int64) string {
	return strings.ToLower(entity) + "|" + strconv.FormatInt(fired/1000, 10) // (an incident is keyed by whole seconds)
}

// Found is the incident GET timeline/incident?number= names: the alert's key on the Alerts page (model, entity, when it
// opened) and whether it is over.
type Found struct {
	Number  int64  `json:"number"`
	ModelID string `json:"modelId"`
	Entity  string `json:"entity"`
	Fired   int64  `json:"fired"`
	Ended   bool   `json:"ended"`
	// Name is the entity's display name as the events say it ("Checkout"; none when no event has it), Severity the
	// alert's severity: what the drawer shows when the Alerts lists have no row for the incident
	Name     string `json:"name,omitempty"`
	Severity string `json:"severity,omitempty"`
}

// HandleIncident is GET timeline/incident?number=: the incident with the running number, for the Alerts page's
// ?incident=. 404 when no incident has it (never made, or forgotten with the timelines). The same readers as the timeline.
func (t *Timeline) HandleIncident(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.ParseInt(r.URL.Query().Get("number"), 10, 64)
	if err != nil || n <= 0 {
		reply.Fail(w, http.StatusBadRequest, "Name the incident by its number.")
		return
	}
	d, err := t.Store.H()
	if err != nil {
		reply.Fail(w, http.StatusServiceUnavailable, "No database: "+err.Error())
		return
	}
	in, ok, err := d.IncidentByNumber(r.Context(), n)
	if err != nil {
		reply.Fail(w, http.StatusServiceUnavailable, "No database: "+err.Error())
		return
	}
	if !ok {
		reply.Fail(w, http.StatusNotFound, "No incident has this number.")
		return
	}
	out := Found{Number: n, ModelID: in.Model, Entity: in.Entity, Fired: in.Fired.UnixMilli(), Ended: !in.Ended.IsZero()}
	// The entity as the events spell it, and whether an event ended the incident
	if events, err := d.AlertEvents(r.Context(), in.Model, in.Entity, in.Fired); err == nil && len(events) > 0 {
		out.Entity = events[0].Entity
		for _, e := range events {
			var detail map[string]any
			if json.Unmarshal([]byte(e.Detail), &detail) != nil {
				continue
			}
			if c, _ := detail["commitment"].(string); c != "" && out.Name == "" {
				out.Name = c
			}
			if s, _ := detail["severity"].(string); s != "" && out.Severity == "" {
				out.Severity = s
			}
		}
		if list := incidentsOf(events); len(list) > 0 && list[0].Ended != 0 {
			out.Ended = true
		}
	}
	reply.SendJSON(w, http.StatusOK, out)
}
