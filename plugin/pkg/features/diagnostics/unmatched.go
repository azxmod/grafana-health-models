package diagnostics

import (
	"context"
	"fmt"
	"time"
)

// unmatchedLines are the firing alerts that belong to no listed model: the datasource's unmatchedAlerts query reads them
// each time the lines are made (nothing is kept), so an alert that is firing is on the page after a restart as well. An
// alert of a model that moved to another resource group is matched by subscription and name and isn't one of them; these
// name a model that isn't listed, or one of a name that two models share in a subscription. Their cards are not posted.
func (a *API) unmatchedLines(ctx context.Context) []diagLine {
	fs, err := a.statusFrames(ctx, "unmatchedAlerts")
	if err != nil {
		return nil
	}
	var out []diagLine
	for _, f := range fs {
		for i := range f.Cols["Fired"] {
			fired := time.UnixMilli(int64(f.Number("Fired", i))).UTC()
			entity := f.Str("Entity", i)
			if entity == "" {
				entity = f.Str("Entity name", i)
			}
			model := f.Str("Model", i)
			out = append(out, diagLine{
				ID: fmt.Sprintf("unmatched-alert-%s-%s-%d", model, f.Str("Entity name", i), fired.Unix()), Area: areaModels, Severity: sevError,
				ModelName: model, Entity: entity, Since: fired, At: fired,
				What: fmt.Sprintf("An alert on %s has been firing since {at:datetime}, but the model it names (%s) is not listed, or another model has its name: no card is posted for it", entity, model)})
		}
	}
	return out
}
