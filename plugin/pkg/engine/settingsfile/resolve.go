package settingsfile

import (
	"fmt"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
)

// Resolve is what the declarations make of the settings against the models and teams as they are now. Nothing is
// written: a declaration that can't be applied (a model nobody lists, a team Grafana lacks, an ambiguous name) is a
// Note and leaves the rest of its entry applied.
//
// Rules:
//   - A name must match exactly one model (the narrowing fields cut it down); more is applied to none.
//   - For one model, an entry with a name wins over a match entry, field by field and subscription by subscription.
//     Two match entries that set the same field differently: the first in file order wins, with a note.
//   - A team's subscription to a model declared twice by name (under the team and under the model, or twice) is
//     applied to neither declaration.
func Resolve(e Entries, in Inputs) Plan {
	r := &resolver{in: in, plan: Plan{Teams: map[string]*TeamPlan{}, Models: map[string]*ModelPlan{}}, entities: map[string]*EntityList{}}
	r.rows = map[string]map[string][]rowDecl{}
	for _, t := range e.Teams {
		r.team(t)
	}
	r.models(e.Models)
	r.settleRows()
	slices.SortFunc(r.plan.Notes, func(a, b Note) int { return strings.Compare(a.What, b.What) })
	return r.plan
}

type resolver struct {
	in       Inputs
	plan     Plan
	entities map[string]*EntityList
	// rows are the declared subscriptions by model ID and team ID
	rows map[string]map[string][]rowDecl
}

type rowDecl struct {
	row      Row
	specific bool
	at       Where
}

// note adds a note about the declaration at, the model (by name) and the team it is about, either "". The model's ID is
// set when exactly one listed model has the name.
func (r *resolver) note(sev string, at Where, model, team, format string, args ...any) *Note {
	n := NewNote(sev, at.String(), fmt.Sprintf(format, args...))
	n.Model, n.Team = model, team
	if found := r.narrowed(model, "", Narrow{}); model != "" && len(found) == 1 {
		n.ModelID = found[0].ID
	}
	r.plan.Notes = append(r.plan.Notes, n)
	return &r.plan.Notes[len(r.plan.Notes)-1]
}

func (r *resolver) teamID(name string) (string, bool) {
	for _, t := range r.in.Teams {
		if strings.EqualFold(strings.TrimSpace(name), t.Name) {
			return t.ID, true
		}
	}
	return "", false
}

func (r *resolver) modelPlan(m Listed) *ModelPlan {
	p := r.plan.Models[m.ID]
	if p == nil {
		p = &ModelPlan{Name: m.Name, Custom: m.Source == "custom", Rows: map[string]Row{}}
		r.plan.Models[m.ID] = p
	}
	return p
}

func (r *resolver) team(t Placed[TeamEntry]) {
	e := t.Entry
	id, ok := r.teamID(e.Name)
	if !ok {
		r.note("warning", t.At, "", e.Name, "Team %q: Grafana has no team of that name, so what the file declares for it is not applied until it exists", e.Name)
		r.plan.Missing = append(r.plan.Missing, MissingTeam{Name: strings.TrimSpace(e.Name), At: t.At.String()})
		return
	}
	p := &TeamPlan{Name: e.Name, At: t.At.String()}
	r.plan.Teams[id] = p
	p.EmailMembers = e.EmailMembers
	p.Email = e.Email
	str := func(v string) *string {
		if v == "" {
			return nil
		}
		return &v
	}
	p.Channel, p.Slack, p.ContactPoint, p.Group = str(e.TeamsChannel), str(e.SlackChannel), str(e.ContactPoint), str(e.Group)
	if e.Workflow != "" {
		name := strings.TrimPrefix(e.Workflow, "$")
		if v, ok := r.env(name); ok {
			v = strings.TrimSpace(v)
			p.Workflow, p.WorkflowFrom = &v, name
		} else {
			r.note("warning", t.At, "", e.Name, "Team %q: the environment has no %s, so the Workflow link is not applied", e.Name, name)
		}
	}
	if len(e.DefaultModels) > 0 {
		var ids []string
		for _, name := range e.DefaultModels {
			if m, ok := r.pick(name, Narrow{}, t.At, " (a default model of team "+e.Name+")"); ok {
				ids = append(ids, m.ID)
			}
		}
		if len(ids) > 0 {
			p.DefaultModels = &ids
		}
	}
	r.mentions(t, id, p)
	for _, f := range e.Follows {
		m, ok := r.pick(f.Model, f.Narrow, t.At, " (followed by team "+e.Name+")")
		if !ok {
			continue
		}
		row, ok := r.subscription(m, ownership.KindFollowing, f.Entities, f.Filter, f.Channel, t.At, e.Name)
		if ok {
			r.declare(m, id, rowDecl{row, true, t.At})
		}
	}
}
