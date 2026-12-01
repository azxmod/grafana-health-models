package settingsfile

import (
	"path"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Which model a name means: the models that fit a name and its narrowing, the one a name picks, and what to say when it
// picks none.

func fold(a, b string) bool { return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) }

// narrowed are the listed models that fit the narrowing (and, with name, the name; with pattern, the pattern).
func (r *resolver) narrowed(name, pattern string, n Narrow) []Listed {
	var out []Listed
	for _, m := range r.in.Models {
		switch {
		case name != "" && !fold(m.Name, name):
			continue
		case pattern != "" && !globMatch(pattern, m.Name):
			continue
		case n.Tenant != "" && !fold(m.Tenant, healthmodels.TenantKey(n.Tenant)) && !fold(m.TenantName, n.Tenant):
			continue
		case n.Subscription != "" && !fold(m.Subscription, n.Subscription):
			continue
		case n.ResourceGroup != "" && !fold(m.ResourceGroup, n.ResourceGroup):
			continue
		case n.Source != "" && !fold(m.Source, n.Source):
			continue
		}
		out = append(out, m)
	}
	return out
}

func globMatch(pattern, name string) bool {
	ok, err := path.Match(strings.ToLower(pattern), strings.ToLower(name))
	return err == nil && ok
}

// pick is the one model a name means; none: a note says why (waits, or says what to add), unless the list is partial
// and the model may only be missing from it.
func (r *resolver) pick(name string, n Narrow, at Where, whose string) (Listed, bool) {
	found := r.narrowed(name, "", n)
	switch len(found) {
	case 1:
		if r.in.ModelsPartial && n.Source == "" {
			// A source that lists models did not answer: the name may fit a model of it too, so it is not told unique yet
			r.note("info", at, name, "", "A source did not list its models, so the name %q can't be told to fit one model yet: add source: to apply it now%s", name, whose).Waiting = true
			r.plan.Transient = true // not judged this round: a lock the name gave stays
			return Listed{}, false
		}
		return found[0], true
	case 0:
		if !r.in.ModelsPartial {
			r.note("info", at, name, "", "No source lists a model named %q yet: what the file declares for it waits%s", name, whose).Waiting = true
		}
	default:
		r.note("warning", at, name, "", "The name %q matches %d models (%s): applied to none; %s%s", name, len(found), describe(found), advise(found, n), whose)
	}
	return Listed{}, false
}

func describe(found []Listed) string {
	var parts []string
	for _, m := range found {
		var p []string
		if m.Source != "" {
			p = append(p, "source "+m.Source)
		}
		if m.Tenant != "" {
			p = append(p, "tenant "+m.Tenant)
		}
		if m.Subscription != "" {
			p = append(p, "subscription "+m.Subscription)
		}
		if m.ResourceGroup != "" {
			p = append(p, "resource group "+m.ResourceGroup)
		}
		parts = append(parts, strings.Join(p, ", "))
	}
	return strings.Join(parts, "; ")
}

// advise names the fields that would tell the models apart and the entry doesn't use yet.
func advise(found []Listed, n Narrow) string {
	var add []string
	differ := func(used string, get func(Listed) string, field string) {
		if used != "" {
			return
		}
		vals := map[string]bool{}
		for _, m := range found {
			vals[strings.ToLower(get(m))] = true
		}
		if len(vals) > 1 {
			add = append(add, field)
		}
	}
	differ(n.Source, func(m Listed) string { return m.Source }, "source")
	differ(n.Tenant, func(m Listed) string { return m.Tenant }, "tenant")
	differ(n.Subscription, func(m Listed) string { return m.Subscription }, "subscription")
	differ(n.ResourceGroup, func(m Listed) string { return m.ResourceGroup }, "resourceGroup")
	if len(add) == 0 {
		return "no field tells them apart"
	}
	return "add " + strings.Join(add, " or ") + " to say which"
}
