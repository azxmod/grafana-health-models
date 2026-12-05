package main

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/features/devseed"
)

// The fast mode's model: the custom demo's online shop, whose commitments the slow seed breaks.
const (
	fastModel     = "custom/online-shop"
	fastModelName = "Online shop"
	fastRoot      = "online-shop"
	fastActor     = "admin"
	fastOwner     = "Application team"
)

// incident is what one template says about the incident it makes: the events, the spans the entity was not healthy in
// (state from-to), and the closed card it leaves.
type incident struct {
	events []devseed.Event
	spans  []span
	card   *devseed.Card
}

type span struct {
	from, to time.Time
	state    string
}

// template is one kind of incident, put at frac (0 to 1) of the days seeded.
type template struct {
	name, entity string
	frac         float64
	build        func(b *builder) incident
}

// builder is the incident being made: its fired time, the entity's names, the team and the card's key.
type builder struct {
	fired         time.Time
	entity, title string
	team, cardKey string
	severity      map[string]string
	windows       *[]maintenance.Window
}

func (b *builder) at(m float64) time.Time {
	return b.fired.Add(time.Duration(m * float64(time.Minute)))
}

func (b *builder) ev(m float64, kind alertevents.Kind, actor string, detail map[string]any) devseed.Event {
	return devseed.Event{At: b.at(m), Kind: string(kind), Actor: actor, Card: b.cardKey, Team: b.team, Detail: detail}
}

func (b *builder) firedEv(state string) devseed.Event {
	return b.ev(0, alertevents.Fired, alertevents.Grafana, map[string]any{"state": state, "severity": b.severity[state],
		"cause": b.title + " is " + state, "source": "Grafana"})
}

func (b *builder) posted(m float64) devseed.Event {
	return b.ev(m, alertevents.Posted, alertevents.Plugin, map[string]any{"channel": "teams", "route": "owner"})
}

func (b *builder) recovered(m float64, extra map[string]any) devseed.Event {
	d := map[string]any{"openSeconds": int64(m * 60)}
	for k, v := range extra {
		d[k] = v
	}
	return b.ev(m, alertevents.Recovered, alertevents.Grafana, d)
}

func (b *builder) toState(m float64, from, to string) devseed.Event {
	return b.ev(m, alertevents.State, alertevents.Grafana, map[string]any{"from": from, "to": to,
		"fromSeverity": b.severity[from], "toSeverity": b.severity[to]})
}

var templates = []template{
	{"degrades and recovers", "checkout", 0.00, func(b *builder) incident {
		return incident{events: []devseed.Event{b.firedEv("Degraded"), b.posted(1), b.recovered(22, nil)},
			spans: []span{{b.at(0), b.at(22), "Degraded"}}}
	}},
	{"escalates", "search", 0.08, func(b *builder) incident {
		return incident{events: []devseed.Event{b.firedEv("Degraded"), b.posted(1), b.toState(9, "Degraded", "Unhealthy"),
			b.ev(9, alertevents.Updated, alertevents.Plugin, map[string]any{"text": "Search errors went above 5 %"}), b.recovered(31, nil)},
			spans: []span{{b.at(0), b.at(9), "Degraded"}, {b.at(9), b.at(31), "Unhealthy"}}}
	}},
	{"held by maintenance", "search", 0.17, func(b *builder) incident {
		name := "Search index rebuild"
		*b.windows = append(*b.windows, pastWindow(name, "Rebuilding the search index, alerts held back", b.at(-5), b.at(18), "Product search"))
		return incident{events: []devseed.Event{b.firedEv("Unhealthy"),
			b.ev(0, alertevents.Held, alertevents.Plugin, map[string]any{"by": "maintenance", "name": name}),
			b.ev(18, alertevents.Released, alertevents.Plugin, map[string]any{"by": "maintenance", "name": name}),
			b.posted(18), b.recovered(40, nil)},
			spans: []span{{b.at(0), b.at(40), "Unhealthy"}}}
	}},
	{"muted until it recovers", "checkout", 0.25, func(b *builder) incident {
		return incident{events: []devseed.Event{b.firedEv("Unhealthy"), b.posted(1),
			b.ev(6, alertevents.Muted, fastActor, map[string]any{"reason": "Known provider outage, waiting for their fix"}),
			b.ev(38, alertevents.Unmuted, alertevents.Plugin, map[string]any{"recovered": true}), b.recovered(38, nil)},
			spans: []span{{b.at(0), b.at(38), "Unhealthy"}}}
	}},
	{"muted for an hour, mute ran out", "checkout", 0.33, func(b *builder) incident {
		return incident{events: []devseed.Event{b.firedEv("Degraded"), b.posted(1),
			b.ev(4, alertevents.Muted, fastActor, map[string]any{"until": b.at(34).Format(time.RFC3339), "reason": "Investigating"}),
			b.ev(34, alertevents.Unmuted, alertevents.Plugin, map[string]any{"expired": true}), b.recovered(47, nil)},
			spans: []span{{b.at(0), b.at(47), "Degraded"}}}
	}},
	{"resolved manually", "checkout", 0.42, func(b *builder) incident {
		reason := "Resolved manually: the rollback is done, the card is no longer needed"
		return incident{events: []devseed.Event{b.firedEv("Unhealthy"), b.posted(1),
			b.ev(14, alertevents.Resolved, fastActor, map[string]any{"reason": reason})},
			spans: []span{{b.at(0), b.at(16), "Unhealthy"}},
			card:  &devseed.Card{By: fastActor, Reason: reason}}
	}},
	{"muted, then resolved manually", "search", 0.50, func(b *builder) incident {
		reason := "Fixed in the next release, nothing more to watch"
		return incident{events: []devseed.Event{b.firedEv("Degraded"), b.posted(1),
			b.ev(5, alertevents.Muted, fastActor, map[string]any{"reason": "Waiting for the release"}),
			b.ev(26, alertevents.Unmuted, fastActor, map[string]any{"resolved": true}),
			b.ev(26, alertevents.Resolved, fastActor, map[string]any{"reason": reason})},
			spans: []span{{b.at(0), b.at(30), "Degraded"}}}
	}},
	{"flaps", "search", 0.58, func(b *builder) incident {
		return incident{events: []devseed.Event{b.firedEv("Degraded"), b.posted(1), b.recovered(10, nil),
			b.ev(12, alertevents.Flapping, alertevents.Grafana, map[string]any{"afterSeconds": 120, "count": 1, "state": "Degraded", "severity": b.severity["Degraded"]}),
			b.recovered(19, nil),
			b.ev(21, alertevents.Flapping, alertevents.Grafana, map[string]any{"afterSeconds": 100, "count": 2, "state": "Degraded", "severity": b.severity["Degraded"]}),
			b.recovered(35, nil)},
			spans: []span{{b.at(0), b.at(10), "Degraded"}, {b.at(12), b.at(19), "Degraded"}, {b.at(21), b.at(35), "Degraded"}}}
	}},
	{"recovery noticed late", "checkout", 0.67, func(b *builder) incident {
		return incident{events: []devseed.Event{b.firedEv("Unhealthy"), b.posted(1),
			b.recovered(52, map[string]any{"noticedLate": true, "noticedAt": b.at(62).Format(time.RFC3339)})},
			spans: []span{{b.at(0), b.at(46), "Unhealthy"}}}
	}},
	{"alert rule paused", "search", 0.75, func(b *builder) incident {
		return incident{events: []devseed.Event{b.firedEv("Degraded"), b.posted(1),
			b.ev(20, alertevents.Closed, alertevents.Plugin, map[string]any{"why": "paused"})},
			spans: []span{{b.at(0), b.at(24), "Degraded"}},
			card:  &devseed.Card{Why: "paused"}}
	}},
	{"back after the rule was resumed", "checkout", 0.83, func(b *builder) incident {
		return incident{events: []devseed.Event{b.firedEv("Degraded"), b.posted(1),
			b.ev(12, alertevents.Closed, alertevents.Plugin, map[string]any{"why": "off"}),
			b.ev(30, alertevents.Back, alertevents.Grafana, map[string]any{"state": "Degraded", "severity": b.severity["Degraded"], "after": "Notifications turned off", "why": "off"}),
			b.recovered(44, nil)},
			spans: []span{{b.at(0), b.at(44), "Degraded"}}}
	}},
	{"degrades and recovers", "search", 0.92, func(b *builder) incident {
		return incident{events: []devseed.Event{b.firedEv("Degraded"), b.posted(1), b.recovered(17, nil)},
			spans: []span{{b.at(0), b.at(17), "Degraded"}}}
	}},
}

var titles2 = map[string]string{"checkout": "Checkout", "search": "Product search"}

func pastWindow(name, reason string, start, end time.Time, entity string) maintenance.Window {
	return maintenance.Window{Name: name, Reason: reason, By: fastActor, Start: start, End: end,
		Targets: []maintenance.Target{{ModelID: fastModel, Model: fastModelName, Entities: []maintenance.TargetEntity{{Name: "search", Title: entity}}}}}
}

// fastPlan is the plan of days of past activity ending shortly before now: an incident of every template spread over the
// days, the health history and signal changes they made, and the maintenance windows. teamID is the owner team's ID ("":
// events without a team).
func fastPlan(now time.Time, days int, tag, teamID string) devseed.Plan {
	p := devseed.Plan{Tag: tag}
	length := time.Duration(days) * 24 * time.Hour
	usable := length - 4*time.Hour
	start := now.Add(-length)
	severity := map[string]string{"Degraded": "Sev3", "Unhealthy": "Sev2"}
	var windows []maintenance.Window
	spans := map[string][]span{}
	for _, t := range templates {
		b := &builder{fired: start.Add(time.Duration(t.frac * float64(usable))).Truncate(time.Second), entity: t.entity,
			title: titles2[t.entity], team: teamID, severity: severity, windows: &windows}
		// the card's name within the run: the server makes its key, apart from every live card's
		b.cardKey = strconv.FormatInt(b.fired.Unix(), 10)
		in := t.build(b)
		p.Alerts = append(p.Alerts, devseed.Alert{Model: fastModel, Entity: t.entity, Fired: b.fired, Commitment: b.title,
			ModelName: fastModelName, Events: in.events})
		spans[t.entity] = append(spans[t.entity], in.spans...)
		spans[fastRoot] = append(spans[fastRoot], in.spans...)
		if in.card != nil {
			c := *in.card
			c.Ref, c.Team, c.Fired, c.Closed = b.cardKey, teamID, b.fired, in.events[len(in.events)-1].At
			c.Labels = map[string]string{"model_id": fastModel, "entity": t.entity, "state": "Degraded", "severity": severity["Degraded"], "alertname": b.title}
			p.Cards = append(p.Cards, c)
		}
	}
	// Two windows with no alert of their own: a patch window on the model, and an upgrade of Checkout that ended early
	patch := start.Add(length / 2).Truncate(time.Hour)
	upgrade := start.Add(length / 4).Truncate(time.Hour)
	p.Windows = append(windows,
		maintenance.Window{Name: "Host patching", Reason: "Patching the shop's hosts", By: fastActor, Start: patch, End: patch.Add(2 * time.Hour),
			Targets: []maintenance.Target{{ModelID: fastModel, Model: fastModelName}}},
		maintenance.Window{Name: "Orders database upgrade", Reason: "Ended early, the upgrade went faster than planned", By: fastActor, Start: upgrade, End: upgrade.Add(45 * time.Minute),
			Targets: []maintenance.Target{{ModelID: fastModel, Model: fastModelName, Entities: []maintenance.TargetEntity{{Name: "checkout", Title: "Checkout"}}}}})
	p.Transitions, p.Signals = history(start.Add(-time.Hour), spans)
	return p
}

// history is the entities' state changes the spans make, each entity healthy before its first and after its last, and the
// error-rate signal of a commitment changing with it.
func history(from time.Time, spans map[string][]span) ([]devseed.Transition, []devseed.Signal) {
	var ts []devseed.Transition
	var gs []devseed.Signal
	for entity, list := range spans {
		slices.SortFunc(list, func(a, b span) int { return a.from.Compare(b.from) })
		ts = append(ts, devseed.Transition{Model: fastModel, Entity: entity, At: from, New: "Healthy", Reason: "First evaluation"})
		prev := "Healthy"
		change := func(at time.Time, state, reason string) {
			if state != prev {
				ts = append(ts, devseed.Transition{Model: fastModel, Entity: entity, At: at, Previous: prev, New: state, Reason: reason})
				prev = state
			}
		}
		signal := func(at time.Time, state string, value float64) {
			gs = append(gs, devseed.Signal{Model: fastModel, Entity: entity, Signal: "error-rate", At: at, State: state, Value: &value})
		}
		for i, s := range list {
			state := s.state
			if entity == fastRoot {
				state = "Degraded"
			}
			change(s.from, state, "A signal below went "+s.state)
			if entity != fastRoot {
				signal(s.from, s.state, map[string]float64{"Degraded": 3, "Unhealthy": 8.5}[s.state])
			}
			// an escalation goes straight on into the next span
			if i+1 < len(list) && list[i+1].from.Equal(s.to) {
				continue
			}
			change(s.to, "Healthy", "Every signal below is healthy")
			if entity != fastRoot {
				signal(s.to, "Healthy", 0.2)
			}
		}
	}
	slices.SortFunc(ts, func(a, b devseed.Transition) int {
		return cmp.Or(a.At.Compare(b.At), strings.Compare(a.Entity, b.Entity))
	})
	slices.SortFunc(gs, func(a, b devseed.Signal) int { return cmp.Or(a.At.Compare(b.At), strings.Compare(a.Entity, b.Entity)) })
	return ts, gs
}
