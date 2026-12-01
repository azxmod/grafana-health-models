package history

import (
	"sort"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// treePath is one row of the model's timeline: an entity at its depth on one path from a root.
type treePath struct {
	entity healthmodels.Entity
	depth  int
}

// treePaths lists every path from the roots depth first, children by display name: an entity with two parents
// appears under both (a cycle stops where it repeats). Entities only reachable through a cycle come last, as roots.
func treePaths(entities []healthmodels.Entity, rels []healthmodels.Relationship) []treePath {
	t := newEntityTree(entities, rels)
	var out []treePath
	visited := map[string]bool{}
	var visit func(name string, depth int, onPath map[string]bool)
	visit = func(name string, depth int, onPath map[string]bool) {
		if onPath[name] {
			return
		}
		visited[name] = true
		out = append(out, treePath{t.byName[name], depth})
		onPath[name] = true
		for _, c := range t.children[name] {
			visit(c, depth+1, onPath)
		}
		delete(onPath, name)
	}
	for _, r := range t.roots {
		visit(r, 0, map[string]bool{})
	}
	for _, e := range entities {
		if !visited[e.Name] {
			visit(e.Name, 0, map[string]bool{})
		}
	}
	return out
}

// treeIndent marks a row label's tree level, one per level. Grafana right-aligns state timeline labels, so
// leading spaces don't show; a dot and an em space do ("· · Order Services" is two levels down).
const treeIndent = "\u00b7\u2003"

// treeOrder lists the entities depth first from the roots (entities without a parent), children by display
// name, each entity once at its first (shallowest) visit, with each one's depth.
func treeOrder(entities []healthmodels.Entity, rels []healthmodels.Relationship) ([]healthmodels.Entity, []int) {
	t := newEntityTree(entities, rels)
	var ordered []healthmodels.Entity
	var depth []int
	seen := map[string]bool{}
	var visit func(name string, d int)
	visit = func(name string, d int) {
		if seen[name] {
			return
		}
		seen[name] = true
		ordered, depth = append(ordered, t.byName[name]), append(depth, d)
		for _, c := range t.children[name] {
			visit(c, d+1)
		}
	}
	for _, r := range t.roots {
		visit(r, 0)
	}
	// Entities only reachable through a cycle
	for _, e := range entities {
		visit(e.Name, 0)
	}
	return ordered, depth
}

// entityTree is a model's entities by name, each one's children (relationships between known entities only) and
// the roots (entities without a parent), both by display name.
type entityTree struct {
	byName   map[string]healthmodels.Entity
	children map[string][]string
	roots    []string
}

func newEntityTree(entities []healthmodels.Entity, rels []healthmodels.Relationship) entityTree {
	t := entityTree{byName: map[string]healthmodels.Entity{}, children: map[string][]string{}}
	for _, e := range entities {
		t.byName[e.Name] = e
	}
	hasParent := map[string]bool{}
	for _, r := range rels {
		p, c := r.Properties.ParentEntityName, r.Properties.ChildEntityName
		if _, ok := t.byName[p]; !ok {
			continue
		}
		if _, ok := t.byName[c]; !ok {
			continue
		}
		t.children[p] = append(t.children[p], c)
		hasParent[c] = true
	}
	byDisplay := func(names []string) {
		sort.Slice(names, func(i, j int) bool {
			return core.DisplayName(t.byName[names[i]]) < core.DisplayName(t.byName[names[j]])
		})
	}
	for _, kids := range t.children {
		byDisplay(kids)
	}
	for _, e := range entities {
		if !hasParent[e.Name] {
			t.roots = append(t.roots, e.Name)
		}
	}
	byDisplay(t.roots)
	return t
}
