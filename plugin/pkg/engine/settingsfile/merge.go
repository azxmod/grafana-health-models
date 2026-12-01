package settingsfile

import (
	"fmt"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
)

// The model entries that apply to a model, merged: a name beats a pattern, field by field.

// contrib is an entry that applies to a model.
type contrib struct {
	e        ModelEntry
	at       Where
	specific bool
}

func (r *resolver) models(entries []Placed[ModelEntry]) {
	by := map[string][]contrib{}
	named := map[string][]Where{}
	var order []string // model IDs in the order they are first claimed
	claim := func(id string, c contrib) {
		if _, seen := by[id]; !seen {
			order = append(order, id)
		}
		by[id] = append(by[id], c)
	}
	for _, p := range entries {
		e := p.Entry
		if e.Name != "" {
			if m, ok := r.pick(e.Name, e.Narrow, p.At, ""); ok {
				claim(m.ID, contrib{e, p.At, true})
				named[m.ID] = append(named[m.ID], p.At)
			}
			continue
		}
		found := r.narrowed("", e.Match, e.Narrow)
		if len(found) == 0 && !r.in.ModelsPartial {
			r.note("info", p.At, "", "", "The pattern %q matches no model yet", e.Match)
		}
		for _, m := range found {
			claim(m.ID, contrib{e, p.At, false})
		}
	}
	for _, id := range order {
		cs := by[id]
		m, _ := r.listed(id)
		if len(named[id]) > 1 {
			var at []string
			for _, w := range named[id] {
				at = append(at, w.String())
			}
			r.note("warning", named[id][0], m.Name, "", "Several entries declare the model (%s): the name entries are applied to none; its patterns still apply", strings.Join(at, ", "))
			cs = slices.DeleteFunc(slices.Clone(cs), func(c contrib) bool { return c.specific })
		}
		r.model(m, cs)
	}
}

func (r *resolver) listed(id string) (Listed, bool) {
	for _, m := range r.in.Models {
		if m.ID == id {
			return m, true
		}
	}
	return Listed{}, false
}

// model merges the entries that apply to a model: the named one first, then the patterns in file order; a field is
// taken from the first that sets it.
func (r *resolver) model(m Listed, cs []contrib) {
	slices.SortStableFunc(cs, func(a, b contrib) int {
		switch {
		case a.specific == b.specific:
			return 0
		case a.specific:
			return -1
		}
		return 1
	})
	p := r.modelPlan(m)
	p.At = cs[0].at.String()
	owners := map[string]contrib{}
	values := map[string]string{}
	// take is whether the entry's value for the field is the one that counts
	take := func(field, value string, c contrib) bool {
		first, taken := owners[field]
		if !taken {
			owners[field], values[field] = c, value
			return true
		}
		if !c.specific && !first.specific && values[field] != value {
			r.note("info", first.at, m.Name, "", "Two patterns set %s differently (%s and %s): the first wins", field, first.at, c.at)
		}
		return false
	}
	for _, c := range cs {
		e := c.e
		if e.Owner != "" && take("owner", strings.ToLower(e.Owner), c) {
			if id, ok := r.teamID(e.Owner); ok {
				p.Owner, p.OwnerName = &id, e.Owner
			} else {
				r.note("warning", c.at, m.Name, "", "Grafana has no team %q, so the owner is not applied", e.Owner)
			}
		}
		if e.Notifications != nil && take("notifications", fmt.Sprint(*e.Notifications), c) {
			v := *e.Notifications
			p.Notifications = &v
		}
		if e.AlertsSource != "" && take("alertsSource", e.AlertsSource, c) {
			v := e.AlertsSource
			if m.Source == "custom" && v == "azure" {
				r.note("warning", c.at, m.Name, "", "A custom model always uses Grafana alerts, so alertsSource azure is not applied")
			} else {
				p.AlertsSource = &v
			}
		}
		for _, t := range e.Teams {
			id, ok := r.teamID(t.Team)
			if !ok {
				r.note("warning", c.at, m.Name, t.Team, "Grafana has no team %q, so its subscription is not applied", t.Team)
				continue
			}
			kind, ents := ownership.KindAssigned, t.ActsOn
			if t.Follows != nil {
				kind, ents = ownership.KindFollowing, t.Follows
			}
			if row, ok := r.subscription(m, kind, ents, t.Filter, t.Channel, c.at, t.Team); ok {
				r.declare(m, id, rowDecl{row, c.specific, c.at})
			}
		}
	}
}
