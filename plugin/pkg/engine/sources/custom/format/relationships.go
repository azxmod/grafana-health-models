package format

import (
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// relationships checks the links (both ends exist, no duplicates, no cycles, every entity under the root, which
// is the entity with the model's name) and builds them.
func (p *parser) relationships(f *File, entities map[string]int) []healthmodels.Relationship {
	var rels []healthmodels.Relationship
	children := map[string][]string{}
	hasParent := map[string]bool{}
	seen := map[[2]string]int{}
	for i, fr := range f.Relationships {
		path := index("relationships", i)
		ok := true
		for _, end := range []struct{ field, name string }{{"parent", fr.Parent}, {"child", fr.Child}} {
			if end.name == "" {
				p.errorf(key(path, end.field), "required")
				ok = false
			} else if _, found := entities[end.name]; !found {
				p.errorf(key(path, end.field), "no entity is named %q", end.name)
				ok = false
			}
		}
		if !ok {
			continue
		}
		if fr.Parent == fr.Child {
			p.errorf(path, "%q can't be its own child", fr.Parent)
			continue
		}
		if j, dup := seen[[2]string{fr.Parent, fr.Child}]; dup {
			p.errorf(path, "the same as relationships[%d]", j)
			continue
		}
		seen[[2]string{fr.Parent, fr.Child}] = i
		children[fr.Parent] = append(children[fr.Parent], fr.Child)
		hasParent[fr.Child] = true
		var r healthmodels.Relationship
		// ':' can't be in a name, so no two relationships get the same one
		r.Name = fr.Parent + ":" + fr.Child
		r.Properties.ParentEntityName, r.Properties.ChildEntityName = fr.Parent, fr.Child
		rels = append(rels, r)
	}
	if f.Name == "" || len(entities) == 0 {
		return rels
	}
	if _, ok := entities[f.Name]; !ok {
		p.errorf("entities", "no entity is named %q: the root entity has the model's name", f.Name)
		return rels
	}
	if hasParent[f.Name] {
		p.errorf("relationships", "the root entity %q can't be a child", f.Name)
	}
	if cycle := findCycle(children); cycle != nil {
		p.errorf("relationships", "a cycle: %s", strings.Join(cycle, " → "))
		return rels
	}
	reached := map[string]bool{f.Name: true}
	queue := []string{f.Name}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for _, c := range children[n] {
			if !reached[c] {
				reached[c] = true
				queue = append(queue, c)
			}
		}
	}
	var orphans []string
	for name := range entities {
		if !reached[name] {
			orphans = append(orphans, name)
		}
	}
	sort.Slice(orphans, func(i, j int) bool { return entities[orphans[i]] < entities[orphans[j]] })
	for _, name := range orphans {
		p.errorf(index("entities", entities[name]), "%q isn't under the root %q: give it a parent in relationships", name, f.Name)
	}
	return rels
}

// findCycle returns one cycle in the graph (its entities, the first again at the end), or nil.
func findCycle(children map[string][]string) []string {
	const (
		visiting = 1
		done     = 2
	)
	state := map[string]int{}
	var stack []string
	var visit func(n string) []string
	visit = func(n string) []string {
		state[n] = visiting
		stack = append(stack, n)
		for _, c := range children[n] {
			switch state[c] {
			case visiting:
				i := slices.Index(stack, c)
				return append(slices.Clone(stack[i:]), c)
			case 0:
				if cycle := visit(c); cycle != nil {
					return cycle
				}
			}
		}
		stack = stack[:len(stack)-1]
		state[n] = done
		return nil
	}
	parents := slices.Sorted(maps.Keys(children))
	for _, n := range parents {
		if state[n] == 0 {
			if cycle := visit(n); cycle != nil {
				return cycle
			}
		}
	}
	return nil
}
