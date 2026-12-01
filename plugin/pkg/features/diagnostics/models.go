package diagnostics

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/evaluator"
)

// The Models lines of Diagnostics: from the models' status, the operations (ownership.ProblemsOf, the rule the model
// drawer uses) and the history in the database. For someone who may not change anything (full false) the errors'
// text is left out: it can name hosts and files.

// diagRun is what one read of the models' lines works on.
type diagRun struct {
	// only is the one model asked for ("": all of them)
	only      string
	full      bool
	rows      []statusRow
	statusErr error
}

// detail is an error's text for someone who may read it, else a pointer to who may.
func (r diagRun) detail(text string) string {
	if r.full {
		return notify.Clip(text, 300)
	}
	return "ask an Editor or Admin for the reason"
}

// because is ": text" for someone who may read errors, else nothing.
func (r diagRun) because(text string) string {
	if r.full {
		return ": " + text
	}
	return ""
}

func (a *API) modelLines(ctx context.Context, run diagRun) ([]diagLine, []string) {
	var out []diagLine
	var problems []string
	if run.statusErr != nil {
		return out, []string{"The models can't be read" + run.because(run.statusErr.Error())}
	}
	ops := a.Ops.Get()
	dest := ops.Destinations()
	dbh, _ := a.dbHandle() // nil without a database: only the lines that need no history
	now := time.Now()
	// An entity's rows are read once per model, for the Unknown lines and for the flapping ones
	var nesting []evaluator.NestingProblem
	if a.NestingProblems != nil {
		nesting = a.NestingProblems(ctx)
	}
	cache := map[string]map[string]db.Entity{}
	entities := func(model string) map[string]db.Entity {
		k := strings.ToLower(model)
		if e, ok := cache[k]; ok {
			return e
		}
		e, _ := dbh.Entities(ctx, model)
		cache[k] = e
		return e
	}
	for _, row := range run.rows {
		id, name := row.id, row.name
		if id == "" {
			// A model file that doesn't validate (named after the file), or a source that can't be listed
			if run.only == "" && row.err != "" {
				what := "A model definition doesn't validate: " + run.detail(strings.ReplaceAll(row.err, "\n", "; "))
				if row.typ == "" {
					what = "The models of " + name + " can't be listed: " + run.detail(row.err)
				}
				out = append(out, diagLine{ID: "definition-" + name, Area: areaModels, Severity: sevError, ModelName: name, What: what})
			}
			continue
		}
		if run.only != "" && !strings.EqualFold(run.only, id) {
			continue
		}
		add := func(l diagLine) {
			l.Area, l.Model, l.ModelName = cmp.Or(l.Area, areaModels), id, name
			if l.Link == nil {
				l.Link = &diagLink{Kind: "model", ID: id, Label: "Open model"}
			}
			out = append(out, l)
		}
		if row.err != "" {
			add(diagLine{ID: "unreadable-" + id, Severity: sevError, What: "The model's entities can't be read: " + run.detail(row.err)})
		}
		if f, ok := a.readFailure(id); ok {
			what := fmt.Sprintf("Reading the model from its source failed %d time(s) in a row%s; the states shown are from the last read", f.Rounds, run.because(notify.Clip(f.Error, 300)))
			sev := sevWarning
			if now.Sub(f.Since) >= healthmodels.SnapshotStaleAfter {
				what += ", more than " + healthmodels.SnapshotStaleAfter.String() + " ago: every state is Unknown"
				sev = sevError
			}
			add(diagLine{ID: "read-" + id, Severity: sev, What: what, Since: f.Since, Count: f.Rounds})
		}
		m := ops.ModelOf(id)
		settings := &diagLink{Kind: "model-settings", ID: id, Label: "Open settings"}
		if m.Owner == "" {
			// Without an owner only the teams that act on or follow entities are notified
			if dbh != nil && m.Posting() && len(m.ActTeams()) == 0 && hasCommitment(entities(id), id) {
				add(diagLine{ID: "no-owner-" + id, Area: areaModels, Severity: sevWarning, What: "The model has no owner and no team acts on its entities: its commitments notify nobody", Link: settings})
			} else {
				add(diagLine{ID: "no-owner-" + id, Area: areaModels, Severity: sevInfo, What: "The model has no owner", Link: settings})
			}
		}
		p := ownership.ProblemsOf(m.Model, dest)
		for _, t := range p.AssignedWithoutChannel {
			if a.teamGone(ctx, t) {
				continue
			}
			add(diagLine{ID: "act-no-channel-" + id + "-" + t, Area: areaModels, Severity: sevWarning, Link: settings,
				What: fmt.Sprintf("%s acts on entities but has no channel; they get no cards", a.TeamName(ctx, t))})
		}
		for _, t := range p.FollowingWithoutChannel {
			if a.teamGone(ctx, t) {
				continue
			}
			add(diagLine{ID: "follow-no-channel-" + id + "-" + t, Area: areaModels, Severity: sevWarning, Link: settings,
				What: fmt.Sprintf("%s follows the model but has no channel; it gets no copies", a.TeamName(ctx, t))})
		}
		for _, t := range slices.Compact(slices.Sorted(slices.Values(append(append([]string{m.Owner}, m.ActTeams()...), m.FollowTeams()...)))) {
			if t != "" && !a.teamGone(ctx, t) && ops.MembersUnreachable(t) {
				add(diagLine{ID: "members-no-email-" + id + "-" + t, Area: areaModels, Severity: sevWarning, Link: settings,
					What: fmt.Sprintf("%s emails its members, but none of them has an email address in Grafana, and it lists none", a.TeamName(ctx, t))})
			}
		}
		if p.OwnerWithoutChannel && m.Posting() {
			add(diagLine{ID: "owner-no-channel-" + id, Area: areaModels, Severity: sevError, Link: settings,
				What: fmt.Sprintf("The owner %s has no channel: it gets no cards", a.TeamName(ctx, m.Owner))})
		}
		if dbh != nil && m.Posting() && (m.Owner != "" || len(m.SubscribedTeams()) > 0) {
			out = append(out, a.gapLines(ctx, dbh, id, name, m.Model, dest, entities(id), now)...)
		}
		for _, p := range nesting {
			if strings.EqualFold(id, p.ModelID) {
				add(diagLine{ID: "nesting-" + id + "-" + p.Entity, Area: areaEntities, Severity: sevWarning, Entity: p.Label, Since: p.Since, At: p.Since,
					What: fmt.Sprintf("%s stands for the health model %s, which can't be read since {at:datetime}, so it is Unknown: %s", p.Label, p.Nests, run.detail(p.Reason))})
			}
		}
		if dbh != nil {
			out = append(out, unknownLines(ctx, dbh, id, name, entities(id), now)...)
		}
	}
	out = a.withSignalErrors(ctx, run, out)
	if dbh != nil {
		fl, err := dbh.Flapping(ctx, now.Add(-flapWindow), a.flapThreshold())
		if err != nil {
			problems = append(problems, "The history can't be read"+run.because(err.Error()))
		}
		for _, fp := range fl {
			if run.only != "" && !strings.EqualFold(run.only, fp.Model) {
				continue
			}
			e, ok := entities(fp.Model)[fp.Entity]
			if !ok || now.Sub(e.LastSeen) > freshEntity {
				continue
			}
			label := cmp.Or(e.DisplayName, fp.Entity)
			out = append(out, diagLine{ID: "flapping-" + fp.Model + "-" + fp.Entity, Area: areaEntities, Severity: sevWarning,
				Model: fp.Model, ModelName: modelNameOf(run.rows, fp.Model), Entity: label, Count: fp.Changes, Since: fp.First,
				What: fmt.Sprintf("%s changed state %d times in the last hour (the last at {at:time})", label, fp.Changes), At: fp.Last,
				Link: &diagLink{Kind: "model", ID: fp.Model, Label: "Open model"}})
		}
	}
	return out, problems
}

// teamGone is whether Grafana no longer has the team: a line about its channel would be about nothing.
func (a *API) teamGone(ctx context.Context, id string) bool {
	return a.TeamGone != nil && a.TeamGone(ctx, id)
}

// readFailure is the failure of the poll's read of the model, if it fails now.
func (a *API) readFailure(id string) (db.RecorderFailure, bool) {
	if a.Failing == nil {
		return db.RecorderFailure{}, false
	}
	for k, f := range a.Failing() {
		if f.Read && !f.List && strings.EqualFold(k, id) {
			return f, true
		}
	}
	return db.RecorderFailure{}, false
}

// unknownLines are the lines the record has for a model: entities and signals Unknown for a while. ents are the
// model's entities as the record last saw them; one that hasn't been seen lately is not reported.
func unknownLines(ctx context.Context, d *db.DB, id, name string, ents map[string]db.Entity, now time.Time) []diagLine {
	var out []diagLine
	last, _ := d.LastStates(ctx, id)
	sigs, _ := d.LastSignalStates(ctx, id)
	for _, eid := range slices.Sorted(maps.Keys(ents)) {
		e := ents[eid]
		if now.Sub(e.LastSeen) > freshEntity {
			continue
		}
		label := cmp.Or(e.DisplayName, eid)
		if t, ok := last[eid]; ok && t.New == db.Unknown && now.Sub(t.At) >= stuckUnknown {
			out = append(out, diagLine{ID: "unknown-" + id + "-" + eid, Area: areaEntities, Severity: sevWarning, Model: id, ModelName: name, Entity: label,
				Since: t.At, At: t.At, What: label + " has been Unknown since {at:datetime}: no data or its signals can't be read",
				Link: &diagLink{Kind: "model", ID: id, Label: "Open model"}})
		}
		for _, sig := range slices.Sorted(maps.Keys(sigs[eid])) {
			if p := sigs[eid][sig]; p.State == db.Unknown && now.Sub(p.At) >= stuckUnknown {
				out = append(out, diagLine{ID: "signal-" + id + "-" + eid + "-" + sig, Area: areaEntities, Severity: sevWarning, Model: id, ModelName: name, Entity: label,
					Since: p.At, What: fmt.Sprintf("The signal %s of %s has no data (Unknown) since {at:datetime}", sig, label), At: p.At,
					Link: &diagLink{Kind: "model", ID: id, Label: "Open model"}})
			}
		}
	}
	return out
}

// hasCommitment reports whether a model's stored entities include a commitment: an entity with a health objective
// that isn't the model's root (healthmodels.IsCommitment).
func hasCommitment(es map[string]db.Entity, modelID string) bool {
	root := strings.ToLower(healthmodels.ModelName(modelID))
	for _, e := range es {
		if e.Objective != nil && strings.ToLower(e.ID) != root {
			return true
		}
	}
	return false
}

// gapLines are the lines for the entities alerting now (open incidents) that the model's teams leave without a card or
// a team that acts on them: nobody receives the card, or only followers get a copy. A model with no team at all is not
// set up and has none (its no-owner line says so).
func (a *API) gapLines(ctx context.Context, d *db.DB, id, name string, m ownership.Model, dest ownership.Destinations, ents map[string]db.Entity, now time.Time) []diagLine {
	open, err := d.OpenIncidents(ctx, id, now)
	if err != nil {
		return nil
	}
	var out []diagLine
	for _, in := range open {
		// The incident keeps the entity in lower case; the subscriptions compare it as written
		entity := in.Entity
		for k := range ents {
			if strings.EqualFold(k, in.Entity) {
				entity = k
				break
			}
		}
		if len(ownership.Route(m, dest, entity)) > 0 {
			continue
		}
		line := diagLine{ID: "gap-" + id + "-" + in.Entity, Area: areaEntities, Severity: sevWarning, Model: id, ModelName: name, Entity: entity,
			Since: in.Fired, At: in.Fired, Link: &diagLink{Kind: "model-settings", ID: id, Label: "Open settings"}}
		if len(ownership.Copies(m, dest, entity)) > 0 {
			line.What = fmt.Sprintf("%s is alerting and no team acts on it: only the teams that follow the model get a copy of its card", entity)
		} else {
			line.What = fmt.Sprintf("%s is alerting and nobody receives its card: the owner and the teams that act on it have no channel, or there are none", entity)
		}
		out = append(out, line)
	}
	slices.SortFunc(out, func(x, y diagLine) int { return strings.Compare(x.ID, y.ID) })
	return out
}
