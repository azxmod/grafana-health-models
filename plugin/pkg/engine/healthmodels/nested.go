package healthmodels

import "strings"

// NestedSignalName is the name to show for the signal Azure adds to a nested model's entity (nestedhealthmodel-
// <GUID>, without a display name): model, the nested model's name (its source's ModelName; "" when the entity nests
// none), as the portal shows it. ok is false for other signals.
func NestedSignalName(s Signal, model string) (name string, ok bool) {
	if model == "" || !strings.HasPrefix(strings.ToLower(s.Name), "nestedhealthmodel-") {
		return "", false
	}
	return model, true
}

// OnlyNests is whether an entity that nests a model has nothing of its own beside it: no signal but the one that carries
// the nested model's state (Azure's nestedhealthmodel-<GUID>), no Log Analytics or Monitor workspace group and no
// resource type (a custom entity's). The caller says that it nests and has no child entity: a nesting entity of that
// kind is drawn as one card with the entity it references (the graph's folded cards). Resource Health isn't counted: the
// resource of such an entity is a health model.
func OnlyNests(e Entity) bool {
	g := e.Properties.SignalGroups
	if e.Properties.ResourceType != "" || g.AzureLogAnalytics != nil || g.AzureMonitorWorkspace != nil {
		return false
	}
	for _, s := range g.AllSignals() {
		if !strings.HasPrefix(strings.ToLower(s.Name), "nestedhealthmodel-") {
			return false
		}
	}
	return true
}
