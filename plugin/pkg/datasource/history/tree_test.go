package history

import (
	"fmt"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestTreeOrder(t *testing.T) {
	ent := func(name, display string) healthmodels.Entity {
		var e healthmodels.Entity
		e.Name, e.Properties.DisplayName = name, display
		return e
	}
	rel := func(p, c string) healthmodels.Relationship {
		var r healthmodels.Relationship
		r.Properties.ParentEntityName, r.Properties.ChildEntityName = p, c
		return r
	}
	entities := []healthmodels.Entity{ent("db", "Database"), ent("root", "Model"), ent("web", "Web"), ent("api", "API")}
	rels := []healthmodels.Relationship{rel("root", "web"), rel("root", "api"), rel("web", "db"), rel("api", "db")}
	ordered, depth := treeOrder(entities, rels)
	var got []string
	for i, e := range ordered {
		got = append(got, fmt.Sprintf("%d:%s", depth[i], e.Name))
	}
	// Depth first, children by display name, the shared db only once (under API, the first visit)
	if want := "0:root 1:api 2:db 1:web"; strings.Join(got, " ") != want {
		t.Errorf("order = %v, want %s", got, want)
	}
}

func TestTreePaths(t *testing.T) {
	ent := func(name, display string) healthmodels.Entity {
		var e healthmodels.Entity
		e.Name, e.Properties.DisplayName = name, display
		return e
	}
	rel := func(p, c string) healthmodels.Relationship {
		var r healthmodels.Relationship
		r.Properties.ParentEntityName, r.Properties.ChildEntityName = p, c
		return r
	}
	entities := []healthmodels.Entity{ent("db", "Database"), ent("root", "Model"), ent("web", "Web"), ent("api", "API")}
	rels := []healthmodels.Relationship{rel("root", "web"), rel("root", "api"), rel("web", "db"), rel("api", "db"),
		rel("db", "web")}
	var got []string
	for _, p := range treePaths(entities, rels) {
		got = append(got, fmt.Sprintf("%d:%s", p.depth, p.entity.Name))
	}
	// The shared db under both parents, like the portal; the cycle db -> web stops where web repeats
	if want := "0:root 1:api 2:db 3:web 1:web 2:db"; strings.Join(got, " ") != want {
		t.Errorf("paths = %v, want %s", got, want)
	}
}
