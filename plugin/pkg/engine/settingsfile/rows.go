package settingsfile

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
)

// The subscriptions a declaration makes: the entities by name, and which declaration counts when a team's subscription
// to a model is declared more than once.

func (r *resolver) entityList(m Listed) (*EntityList, error) {
	if l, ok := r.entities[m.ID]; ok {
		return l, nil
	}
	if r.in.Entities == nil {
		return nil, fmt.Errorf("the entities can't be read")
	}
	l, err := r.in.Entities(m.ID)
	if err != nil {
		r.plan.Transient = true // not read now: what the plan lacks says nothing of what is no longer declared
		return nil, err
	}
	r.entities[m.ID] = &l
	return &l, nil
}

// subscription makes the row a declaration says for the model: its entities by name (a name the model lacks is a
// note; nothing left to subscribe to is no row).
func (r *resolver) subscription(m Listed, kind string, ents *Entities, filter, channel string, at Where, team string) (Row, bool) {
	row := Row{Kind: kind, Filter: filter, Channel: channel}
	if kind == ownership.KindFollowing && row.Filter == "" {
		row.Filter = ownership.FilterAll
	}
	if ents == nil || ents.All {
		if kind == ownership.KindFollowing {
			row.All = true
			return row, true
		}
		l, err := r.entityList(m)
		if err != nil {
			r.note("warning", at, m.Name, team, "The entities can't be read, so all is not applied: %v", err)
			return row, false
		}
		row.Entities = slices.Clone(l.All)
		return row, len(row.Entities) > 0
	}
	l, err := r.entityList(m)
	if err != nil {
		r.note("warning", at, m.Name, team, "The entities can't be read, so its entities are not applied: %v", err)
		return row, false
	}
	for _, n := range ents.Names {
		ids := l.ByName[strings.ToLower(strings.TrimSpace(n))]
		switch len(ids) {
		case 0:
			r.note("warning", at, m.Name, team, "The model has no entity named %q", n)
		case 1:
			row.Entities = append(row.Entities, ids[0])
		default:
			r.note("warning", at, m.Name, team, "Several entities are named %q, so it is left out", n)
		}
	}
	return row, len(row.Entities) > 0
}

func (r *resolver) declare(m Listed, team string, d rowDecl) {
	if r.rows[m.ID] == nil {
		r.rows[m.ID] = map[string][]rowDecl{}
	}
	r.rows[m.ID][team] = append(r.rows[m.ID][team], d)
}

// settleRows picks, for each team and model, the declaration that counts.
func (r *resolver) settleRows() {
	for _, id := range slices.Sorted(maps.Keys(r.rows)) {
		m, ok := r.listed(id)
		if !ok {
			continue
		}
		for team, ds := range r.rows[id] {
			var specific, general []rowDecl
			for _, d := range ds {
				if d.specific {
					specific = append(specific, d)
				} else {
					general = append(general, d)
				}
			}
			var use *rowDecl
			switch {
			case len(specific) > 1:
				var at []string
				for _, d := range specific {
					at = append(at, d.at.String())
				}
				name := team
				for _, t := range r.in.Teams {
					if t.ID == team {
						name = t.Name
					}
				}
				r.note("warning", specific[0].at, m.Name, name, "The subscription of team %q is declared more than once (%s), so it is applied from none of them", name, strings.Join(at, ", "))
			case len(specific) == 1:
				use = &specific[0]
			case len(general) > 0:
				use = &general[0]
				for _, d := range general[1:] {
					if fmt.Sprint(d.row) != fmt.Sprint(use.row) {
						r.note("info", use.at, m.Name, "", "Two patterns subscribe a team differently (%s and %s): the first wins", use.at, d.at)
					}
				}
			}
			if use != nil {
				r.modelPlan(m).Rows[team] = use.row
			}
		}
	}
}
