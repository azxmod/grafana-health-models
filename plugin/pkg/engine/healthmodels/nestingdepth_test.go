package healthmodels

import (
	"context"
	"fmt"
	"testing"
)

func TestNestingDepthSetting(t *testing.T) {
	for in, want := range map[string]int{`6`: 6, `"6"`: 6, ``: 0, `0`: 0, `11`: 0, `"x"`: 0, `1`: 1, `10`: 10} {
		if got := ParseNestingDepth([]byte(in)); got != want {
			t.Errorf("ParseNestingDepth(%s) = %d, want %d", in, got, want)
		}
	}
	if ClampNestingDepth(0) != DefaultNestingDepth || ClampNestingDepth(99) != NestingDepthMax || ClampNestingDepth(2) != 2 {
		t.Error("ClampNestingDepth")
	}
}

// The depth limit decides how many levels open; the next failing nested model is one "+N more" card.
func TestExpandNestedDepthIsConfigurable(t *testing.T) {
	f := fakeModels{entities: map[string][]Entity{}, rels: map[string][]Relationship{}, nests: map[string][2]string{}}
	for i := range 6 {
		id, next := fmt.Sprintf("m%d", i), fmt.Sprintf("m%d", i+1)
		f.entities[id] = []Entity{ent(id, "Unhealthy"), ent("n", "Unhealthy")}
		f.rels[id] = []Relationship{rel(id, "n")}
		f.nests[id+"/n"] = [2]string{next, ""}
	}
	f.entities["m6"] = []Entity{ent("m6", "Unhealthy"), ent("bad", "Unhealthy")}
	for depth, wantEntities := range map[int]int{1: 2, 2: 3, 3: 4} {
		x, _ := ExpandNested(context.Background(), f, "m0", "", depth, false)
		// one entity per opened level, plus the "+N more" card
		if len(x.Entities) != wantEntities || x.Entities[len(x.Entities)-1].More == 0 {
			t.Errorf("depth %d: %d entities %v, want %d ending in +N more", depth, len(x.Entities), keys(x), wantEntities)
		}
	}
}
