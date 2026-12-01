package format

import (
	"sort"
	"strings"
)

// NestedSignalPrefix starts the name of the signal a nesting entity shows for the nested model's state, as Azure
// adds one (nestedhealthmodel-<GUID>) to its nesting entities: healthmodels.NestedSignalName recognizes it.
const NestedSignalPrefix = "nestedhealthmodel-"

// NestedSignal is the name of the nested model's signal on the entity.
func NestedSignal(entity string) string { return NestedSignalPrefix + entity }

// Nested is the name of the model that the entity nests and the entity of it taken (its root, which has the
// model's name, when the file names none); ok is false for an entity that nests none.
func (m *Model) Nested(entity string) (model, nestedEntity string, ok bool) {
	for _, e := range m.Entities {
		if e.Name != entity || e.Properties.Nests == nil || e.Properties.Nests.Source != "" {
			continue
		}
		n := e.Properties.Nests
		model = strings.TrimPrefix(n.ModelID, Prefix)
		if nestedEntity = n.Entity; nestedEntity == "" {
			nestedEntity = model
		}
		return model, nestedEntity, true
	}
	return "", "", false
}

// nests are the names of the models m's entities nest, sorted.
func (m *Model) nests() []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range m.Entities {
		if n := e.Properties.Nests; n != nil && n.Source == "" {
			if name := strings.TrimPrefix(n.ModelID, Prefix); !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	sort.Strings(out)
	return out
}

// NestingCycles finds the models that nest each other in a ring (a model nesting itself too), by model name, with
// the ring as a path ("a → b → a") for the error. A model nesting one that isn't there isn't in a cycle.
func NestingCycles(models []*Model) map[string]string {
	by := map[string]*Model{}
	for _, m := range models {
		by[m.Model.Name] = m
	}
	cycles := map[string]string{}
	for _, m := range models {
		start := m.Model.Name
		visited := map[string]bool{start: true}
		var walk func(name string, path []string) []string
		walk = func(name string, path []string) []string {
			cur := by[name]
			if cur == nil {
				return nil
			}
			for _, next := range cur.nests() {
				if next == start {
					return append(path, start)
				}
				if visited[next] {
					continue
				}
				visited[next] = true
				if found := walk(next, append(path[:len(path):len(path)], next)); found != nil {
					return found
				}
			}
			return nil
		}
		if path := walk(start, []string{start}); path != nil {
			cycles[start] = strings.Join(path, " → ")
		}
	}
	return cycles
}

// NestedFirst orders models so that each comes after the models it nests (the evaluator settles a nested model
// first). The models must have no cycle (NestingCycles).
func NestedFirst(models []*Model) []*Model {
	by := map[string]*Model{}
	for _, m := range models {
		by[m.Model.Name] = m
	}
	done := map[string]bool{}
	var out []*Model
	var visit func(m *Model)
	visit = func(m *Model) {
		if done[m.Model.Name] {
			return
		}
		done[m.Model.Name] = true
		for _, n := range m.nests() {
			if nm := by[n]; nm != nil {
				visit(nm)
			}
		}
		out = append(out, m)
	}
	for _, m := range models {
		visit(m)
	}
	return out
}
