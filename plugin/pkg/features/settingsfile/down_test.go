package settingsfile

import (
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// A name without source: that applied while every source answered keeps its locks, and so do the team's settings that name
// a model, when a source goes down: the name can't be told unique then, which is not a reason to unlock.
func TestAnUnnarrowedNameKeepsItsLocksWhileASourceIsDown(t *testing.T) {
	x := newFixture(t)
	x.write("teams:\n  - name: Platform team\n    defaultModels: [online-shop]\nmodels:\n  - name: online-shop\n    owner: Application team\n    notifications: false\n")
	x.apply()
	if got := managed(x, "custom/online-shop"); got != "notifications,owner|" || strings.Join(x.ops().Teams["2"].Managed, ",") != "defaultModels" {
		t.Fatalf("applied: %s %v", got, x.ops().Teams["2"].Managed)
	}
	modelRev, teamRev := x.ops().Rev(state.KindModel, "custom/online-shop"), x.ops().Rev(state.KindTeam, "2")
	x.partial = true
	x.later()
	x.apply()
	if got := managed(x, "custom/online-shop"); got != "notifications,owner|" {
		t.Errorf("the model's locks lifted: %s", got)
	}
	if got := x.ops().Teams["2"].Managed; strings.Join(got, ",") != "defaultModels" {
		t.Errorf("the team's lock lifted: %v", got)
	}
	if x.ops().Rev(state.KindModel, "custom/online-shop") != modelRev || x.ops().Rev(state.KindTeam, "2") != teamRev {
		t.Error("a revision changed")
	}
}

// A datasource that failed whole (the union's marker frame, with two or more datasources) says nothing of the models of
// its sources: nothing is lifted, however the datasource that answered judges them.
func TestADatasourceThatFailsWholeLiftsNothing(t *testing.T) {
	x := newFixture(t)
	x.models = append(x.models, azure("/s/1/example-shop", "example-shop"))
	x.write("models:\n  - match: \"*-shop\"\n    notifications: false\n")
	x.apply()
	if got := managed(x, "/s/1/example-shop"); got != "notifications|" {
		t.Fatalf("applied: %s", got)
	}
	x.models, x.dsDown = x.models[:2], true // the datasource that listed it failed; the other judges every ID it is asked
	x.write("# nothing declared\n")
	x.apply()
	if got := managed(x, "/s/1/example-shop"); got != "notifications|" {
		t.Errorf("lifted by a datasource that failed: %s", got)
	}
	x.dsDown = false
	x.later()
	x.apply()
	if got := managed(x, "/s/1/example-shop"); got != "|" {
		t.Errorf("not lifted when every datasource answers: %s", got)
	}
}
