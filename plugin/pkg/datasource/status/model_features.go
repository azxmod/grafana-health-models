package status

import (
	"context"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
)

// modelFeatures lists what the model's source has beyond the views every source has, as a variable frame: the dashboard's
// hidden variable, which its conditional rendering reads ("resourceHealth": the Resource Health tab; "annotations":
// the Data annotations tab).
func (d *Views) modelFeatures(ctx context.Context, q core.Query, _ backend.DataQuery) (data.Frames, error) {
	var features []string
	if d.Opt().HasResourceHealth(q.ModelID) && d.entityHasResourceHealth(ctx, q) {
		features = append(features, "resourceHealth")
	}
	if d.Opt().HasAnnotations(q.ModelID) {
		features = append(features, "annotations")
	}
	return data.Frames{core.VariableFrame(features, features)}, nil
}

// entityHasResourceHealth: with an entity picked, whether Resource Health can have events for it (an entity that nests a
// model has none); without one, or when the entity can't be read, the model's source decides alone.
func (d *Views) entityHasResourceHealth(ctx context.Context, q core.Query) bool {
	if q.Entity == "" {
		return true
	}
	e, err := d.Sources.Entity(ctx, q.ModelID, q.Entity)
	if err != nil {
		return true
	}
	return d.Opt().ResourceHealthCovers(q.ModelID, *e)
}
