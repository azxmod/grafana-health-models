package settingsfile

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// azure is a model of the Azure source, as the model list has it.
func azure(id, name string) [7]string {
	return [7]string{id, name, "t-contoso", "", "azure", "s1", "rg-a"}
}

func managed(x *fixture, id string) string {
	m := x.ops().ModelOf(id)
	return strings.Join(m.Managed, ",") + "|" + strings.Join(m.ManagedRows, ",")
}

// A model that one file declares by name and another by a pattern keeps the pattern's lock while the pattern's file has an
// error: a file with an error says nothing of what it would declare.
func TestABrokenFileKeepsTheLocksAnotherFileStillDeclares(t *testing.T) {
	x := newFixture(t)
	x.writeAs("a.yaml", "models:\n  - name: online-shop\n    owner: Application team\n")
	x.writeAs("b.yaml", "models:\n  - match: \"online-*\"\n    notifications: false\n")
	x.apply()
	if got := managed(x, "custom/online-shop"); got != "notifications,owner|" {
		t.Fatalf("applied: %s", got)
	}
	x.writeAs("b.yaml", "models: [")
	x.apply()
	if got := managed(x, "custom/online-shop"); got != "notifications,owner|" {
		t.Errorf("a broken file unlocked what it declared: %s", got)
	}
	x.writeAs("b.yaml", "# nothing\n")
	x.apply()
	if got := managed(x, "custom/online-shop"); got != "owner|" {
		t.Errorf("removed from a file that reads: %s", got)
	}
}

// A subscription whose entities can't be read this round, and a contact point Grafana can't list, are not judged: their
// locks stay.
func TestWhatCouldNotBeReadKeepsItsLock(t *testing.T) {
	x := newFixture(t)
	var names []string
	var listErr error
	x.f.Deps.ContactPoints = func(context.Context) ([]string, error) { return names, listErr }
	names = []string{"Pager"}
	x.write("teams:\n  - name: Platform team\n    contactPoint: Pager\nmodels:\n  - name: online-shop\n    teams:\n      - team: Platform team\n        actsOn: [Cache]\n")
	x.apply()
	if got := managed(x, "custom/online-shop"); got != "|2" || strings.Join(x.ops().Teams["2"].Managed, ",") != "contactPoint" {
		t.Fatalf("applied: %s %v", got, x.ops().Teams["2"].Managed)
	}
	rev := x.ops().Rev(state.KindModel, "custom/online-shop")
	x.entitiesErr, listErr = true, errors.New("down")
	x.later()
	x.apply()
	if got := managed(x, "custom/online-shop"); got != "|2" {
		t.Errorf("the row of a model whose entities can't be read is unlocked: %s", got)
	}
	if got := x.ops().Teams["2"].Managed; strings.Join(got, ",") != "contactPoint" {
		t.Errorf("a contact point that can't be checked is unlocked: %v", got)
	}
	if x.ops().Rev(state.KindModel, "custom/online-shop") != rev {
		t.Error("the lock was rewritten")
	}
}

// (a) Azure is down: what only a pattern locks on its models stays locked, and comes back without a rewrite.
func TestAnAzureModelLockedByAPatternStaysLockedWhileAzureIsDown(t *testing.T) {
	x := newFixture(t)
	x.models = append(x.models, azure("/s/1/example-shop", "example-shop"))
	x.write("models:\n  - match: \"*-shop\"\n    notifications: false\n")
	x.apply()
	if got := managed(x, "/s/1/example-shop"); got != "notifications|" {
		t.Fatalf("applied: %s", got)
	}
	rev := x.ops().Rev(state.KindModel, "/s/1/example-shop")
	x.models, x.partial = x.models[:2], true
	x.unjudged = func(check []string) []string {
		return slices.DeleteFunc(slices.Clone(check), func(k string) bool { return strings.HasPrefix(k, "custom/") })
	}
	x.later()
	x.apply()
	if got := managed(x, "/s/1/example-shop"); got != "notifications|" {
		t.Errorf("unlocked while Azure is down: %s", got)
	}
	x.models, x.partial, x.unjudged = append(x.models, azure("/s/1/example-shop", "example-shop")), false, nil
	x.later()
	x.apply()
	if got := managed(x, "/s/1/example-shop"); got != "notifications|" || x.ops().Rev(state.KindModel, "/s/1/example-shop") != rev {
		t.Errorf("a flap rewrote the lock: %s, revision %d to %d", got, rev, x.ops().Rev(state.KindModel, "/s/1/example-shop"))
	}
}

// (b) A name that fits an Azure and a custom model is applied to none; with Azure down only the custom one is listed, and
// the name is not applied to it unless it says source.
func TestANameIsNotToldUniqueWhileASourceIsDown(t *testing.T) {
	x := newFixture(t)
	x.models = append(x.models, [7]string{"custom/shop", "shop", "default", "", "custom", "", ""}, azure("/s/1/shop", "shop"))
	x.write("models:\n  - name: shop\n    owner: Platform team\n")
	x.apply()
	if len(x.ops().Models) != 0 || !strings.Contains(x.notes(), "matches 2 models") {
		t.Fatalf("ambiguous: %d models, %q", len(x.ops().Models), x.notes())
	}
	x.models, x.partial = x.models[:3], true
	x.later()
	x.apply()
	if x.ops().ModelOf("custom/shop").Owner != "" || !strings.Contains(x.notes(), "A source did not list its models") {
		t.Errorf("written to the wrong model: owner %q, notes %q", x.ops().ModelOf("custom/shop").Owner, x.notes())
	}
	x.write("models:\n  - name: shop\n    source: custom\n    owner: Platform team\n")
	x.apply()
	if x.ops().ModelOf("custom/shop").Owner != "2" {
		t.Errorf("narrowed to the source that answered: %q", x.ops().ModelOf("custom/shop").Owner)
	}
}

// (c) A source answers with no model (a lost permission): its declarations wait, and the locks of its models stay.
func TestASourceThatAnswersEmptyUnlocksNothing(t *testing.T) {
	x := newFixture(t)
	x.models = append(x.models, azure("/s/1/example-shop", "example-shop"))
	x.write("models:\n  - name: example-shop\n    owner: Platform team\n")
	x.apply()
	if got := managed(x, "/s/1/example-shop"); got != "owner|" {
		t.Fatalf("applied: %s", got)
	}
	x.models = x.models[:2] // not partial: the source says it has none
	x.unjudged = func(check []string) []string {
		return slices.DeleteFunc(slices.Clone(check), func(k string) bool { return strings.HasPrefix(k, "custom/") })
	}
	x.later()
	x.apply()
	if got := managed(x, "/s/1/example-shop"); got != "owner|" {
		t.Errorf("unlocked by an empty answer: %s", got)
	}
	if !strings.Contains(x.notes(), "No source lists a model named") {
		t.Errorf("the declaration doesn't wait: %q", x.notes())
	}
	// A source that lists completely again, without the model: it is judged, so the lock lifts
	x.unjudged = func([]string) []string { return nil }
	x.later()
	x.apply()
	if got := managed(x, "/s/1/example-shop"); got != "|" {
		t.Errorf("a judged model that no declaration names stays locked: %s", got)
	}
}
