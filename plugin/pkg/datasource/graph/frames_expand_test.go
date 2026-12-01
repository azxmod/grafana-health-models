package graph

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// The "+N more" card has a value for every column of the nodes frame.
func TestMoreCardFitsTheNodesFrame(t *testing.T) {
	frames := graphFrames("m", nil, nil, nil, nil, nil)
	appendMore(frames[0], healthmodels.ExpandedEntity{Key: "a|more", ModelID: "m2", More: 3}, "payments")
	if frames[0].Rows() != 1 || dstest.Col(frames[0], "title").At(0) != "+3 more" {
		t.Fatalf("rows %d, title %v", frames[0].Rows(), dstest.Col(frames[0], "title").At(0))
	}
}

// A nesting entity left closed because its model is open elsewhere says where: the sharedWith column holds the key of
// the card with the full copy, and every other card has "".
func TestMarkSharedFillsTheSharedWithColumn(t *testing.T) {
	entities := []healthmodels.Entity{{Name: "north"}, {Name: "south"}}
	frames := graphFrames("m", entities, nil, nil, nil, nil)
	markShared(frames[0], map[string]string{"south": "north"})
	col := dstest.Col(frames[0], "sharedWith")
	if col.At(0) != "" || col.At(1) != "north" {
		t.Fatalf("sharedWith = %v, %v", col.At(0), col.At(1))
	}
	if by := dstest.Col(frames[0], "sharedBy"); by.At(0) != "south" || by.At(1) != "" {
		t.Fatalf("sharedBy = %v, %v", by.At(0), by.At(1))
	}
}

// A card says where it comes from, and a name with the path separator in it stays one entity name: a client reads
// kind, parentKey and name, never the id.
func TestNodesCarryTheirKindParentAndName(t *testing.T) {
	entities := []healthmodels.Entity{{Name: "a|b"}}
	frames := graphFrames("m", entities, nil, nil, nil, nil)
	appendMore(frames[0], healthmodels.ExpandedEntity{Key: "nest|+more", Parent: "nest", ModelID: "m2", More: 2}, "payments")
	field := func(name string, row int) any {
		for _, f := range frames[0].Fields {
			if f.Name == name {
				return f.At(row)
			}
		}
		t.Fatalf("no field %q", name)
		return nil
	}
	if field("kind", 0) != KindOwn || field("parentKey", 0) != "" || field("name", 0) != "a|b" {
		t.Errorf("own: kind %v, parentKey %v, name %v", field("kind", 0), field("parentKey", 0), field("name", 0))
	}
	if field("kind", 1) != KindNested || field("parentKey", 1) != "nest" || field("name", 1) != "" {
		t.Errorf("more: kind %v, parentKey %v, name %v", field("kind", 1), field("parentKey", 1), field("name", 1))
	}
}
