package graphlayout

import (
	"slices"
	"testing"
)

func TestNewGroups(t *testing.T) {
	origins := []Origin{
		{ID: "root", Kind: KindOwn}, {ID: "web", Kind: KindOwn},
		{ID: "db", Kind: KindNested, Parent: "web"}, {ID: "disk", Kind: KindNested, Parent: "db"},
		{ID: "p1", Kind: KindParent, Parent: "up"}, {ID: "p2", Kind: KindParent, Parent: "up"},
	}
	ids := []string{"root", "web", "db", "disk", "p1", "p2"}
	gs := NewGroups(origins, ids)
	var keys []string
	for _, g := range gs.List() {
		keys = append(keys, g.Key+"/"+g.Kind)
	}
	if want := []string{"/own", "web/nested", "db/nested", "up/parent"}; !slices.Equal(keys, want) {
		t.Fatalf("groups = %v, want %v", keys, want)
	}
	web, _ := gs.Group("web")
	db, _ := gs.Group("db")
	up, _ := gs.Group("up")
	if !slices.Equal(web.Members, []string{"db", "disk"}) || web.Depth != 1 || web.Parent != "" || !slices.Equal(web.Openers, []string{"web"}) {
		t.Errorf("web = %+v", web)
	}
	if !slices.Equal(db.Members, []string{"disk"}) || db.Depth != 2 || db.Parent != "web" {
		t.Errorf("db = %+v", db)
	}
	if !slices.Equal(up.Members, []string{"p1", "p2"}) || up.Depth != 2 || len(up.Openers) != 0 {
		t.Errorf("up = %+v", up)
	}
	for id, want := range map[string]int{"root": 0, "db": 1, "disk": 2, "p1": 2} {
		if got := gs.Levels(id); got != want {
			t.Errorf("Levels(%s) = %d, want %d", id, got, want)
		}
	}
	if a, ok := gs.Anchor("disk"); !ok || a != "web" {
		t.Errorf("Anchor(disk) = %q %v, want web", a, ok)
	}
	if _, ok := gs.Anchor("p1"); ok {
		t.Error("a model above has no anchor")
	}
}
