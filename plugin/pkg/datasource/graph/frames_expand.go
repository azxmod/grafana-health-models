package graph

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"
)

// expand adds to the graph the nested models below its failing nesting entities (q.ExpandNested, below q.Entity; every nesting entity's with all):
// their entities as nodes keyed by path (healthmodels.ExpandedEntity.Key), the model each belongs to, and the edges
// from the nesting entity. A failure to read a nested model leaves it closed, so the graph is still the model's.
func (d *Views) expand(ctx context.Context, q core.Query, frames data.Frames, typeNames resourcetypes.Set, pure map[string]bool, reads *modelReads) {
	exp, err := healthmodels.ExpandNested(ctx, reads, q.ModelID, q.Entity, d.nestingDepth(ctx, q), q.ExpandNested == core.ExpandAll)
	if err != nil {
		log.DefaultLogger.Warn("Expanding the nested entities failed", "model", q.ModelID, "error", err)
		return
	}
	nodes, edges := frames[0], frames[1]
	for _, x := range exp.Entities {
		if x.More > 0 {
			appendMore(nodes, x, d.Sources.ModelName(x.ModelID))
			continue
		}
		e := x.Entity
		nested := d.Opt().NestedModel(x.ModelID, e)
		f := d.faceOf(x.ModelID, e, nested, typeNames)
		if nested.ID != "" {
			s := reads.get(ctx, x.ModelID)
			pure[x.Key] = pureNesting(e, nested, s.hasChild, s.root)
		}
		nodes.AppendRow(x.Key, f.title, cmp.Or(e.Properties.HealthState, "Unknown"), e.Properties.Impact, f.icon,
			int64(0), int64(0), core.TagsJSON(e.Properties.Tags), false, (*float64)(nil), (*float64)(nil),
			f.issues, f.issueState, nested.ID, nested.Name, nested.Entity, f.resourceType, f.typeIcon, int64(0), int64(0),
			d.Sources.ModelName(x.ModelID), x.ModelID, entityDescription(e), KindNested, x.Parent, e.Name, f.signalError, "", "", "", "")
	}
	for _, e := range exp.Edges {
		edges.AppendRow(e.Source+"->"+e.Target, e.Source, e.Target)
	}
	markShared(nodes, exp.Shared)
}

// markShared sets the sharedWith column of the nesting entities that were left closed because their nested model is
// open at another place (healthmodels.Expansion.Shared, by key), and the sharedBy column of the card that holds the
// full copy: the keys of those closed cards, one per line, in the order of the rows.
func markShared(nodes *data.Frame, shared map[string]string) {
	if len(shared) == 0 {
		return
	}
	ids, _ := nodes.FieldByName("id")
	col, _ := nodes.FieldByName("sharedWith")
	by := map[string][]string{}
	for i := 0; i < ids.Len(); i++ {
		id := ids.At(i).(string)
		if first, ok := shared[id]; ok {
			col.Set(i, first)
			by[first] = append(by[first], id)
		}
	}
	byCol, _ := nodes.FieldByName("sharedBy")
	for i := 0; i < ids.Len(); i++ {
		if keys := by[ids.At(i).(string)]; len(keys) > 0 {
			byCol.Set(i, strings.Join(keys, "\n"))
		}
	}
}

// nestingDepth is how many levels of nested models open: the query's, else the app's nestingDepth setting, else the
// default (0).
func (d *Views) nestingDepth(ctx context.Context, q core.Query) int {
	if q.NestingDepth > 0 || d.App == nil {
		return int(q.NestingDepth)
	}
	if s, err := d.App.Get(ctx); err == nil {
		return s.NestingDepth
	}
	return 0
}

// appendMore adds the "+N more" card of a failing nested model that wasn't opened (healthmodels.ExpandedEntity.More).
func appendMore(nodes *data.Frame, x healthmodels.ExpandedEntity, modelName string) {
	nodes.AppendRow(x.Key, fmt.Sprintf("+%d more", x.More), "Unknown", "Not opened", "",
		int64(0), int64(0), "", false, (*float64)(nil), (*float64)(nil), "", "", "", "", "", "", "", int64(0), int64(0),
		modelName, x.ModelID, "", KindNested, x.Parent, "", "", "", "", "", "")
}

// entityDescription is the description the model's author gave the entity's alert for its current state ("" for none).
func entityDescription(e healthmodels.Entity) string {
	a := e.Properties.Alerts
	if a == nil {
		return ""
	}
	switch e.Properties.HealthState {
	case "Unhealthy":
		if a.Unhealthy != nil {
			return a.Unhealthy.Description
		}
	case "Degraded":
		if a.Degraded != nil {
			return a.Degraded.Description
		}
	}
	return ""
}
