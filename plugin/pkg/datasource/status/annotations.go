package status

import (
	"cmp"
	"context"
	"sort"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// annotations is the notes on the model's entities (or the entity's) in the time range, from the model's source
// (healthmodels.Annotator): a frame Grafana takes as annotations. A source without notes gives an empty frame.
func (d *Views) annotations(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	list, err := d.Opt().Annotations(ctx, q.ModelID, q.Entity, dq.TimeRange.From, dq.TimeRange.To)
	if err != nil && !core.IsNotSupported(err) {
		return nil, err
	}
	// The app's maintenance windows are bands on the entities they cover, whatever the model's source
	if notes := d.MaintenanceNotes(ctx, q.ModelID, q.Entity, dq.TimeRange.From, dq.TimeRange.To); len(notes) > 0 {
		list = append(list, notes...)
		sort.SliceStable(list, func(i, j int) bool { return list[i].Time.Before(list[j].Time) })
	}
	return data.Frames{annotationsFrame(list)}, nil
}

// entityTag starts the tag naming the entity a note is on (the graph panel's ENTITY_TAG); the custom models' tag
// convention uses it too.
const entityTag = "azx-entity:"

// annotationsFrame has the fields Grafana's annotation support reads by name: time, title (the entity), text and
// tags (comma-separated, each key=value or just the key); entity is the entity's name, for filtering.
func annotationsFrame(list []healthmodels.Annotation) *data.Frame {
	n := len(list)
	ends := make([]*time.Time, n)
	times, entities, texts, tags := make([]time.Time, n), make([]string, n), make([]string, n), make([]string, n)
	for i, a := range list {
		times[i], entities[i] = a.Time, a.Entity
		if !a.TimeEnd.IsZero() {
			ends[i] = &list[i].TimeEnd
		}
		line := annotationTags(a.Tags)
		// The entity's tag lets the timeline panel put the note on the entity's row
		tags[i] = strings.Join(append([]string{entityTag + a.Entity}, line...), ",")
		texts[i] = a.Text
		if texts[i] == "" {
			texts[i] = strings.Join(line, ", ")
		}
	}
	titleOf := make([]string, n)
	for i, a := range list {
		titleOf[i] = cmp.Or(a.Title, a.Entity)
	}
	return data.NewFrame("annotations",
		data.NewField("time", nil, times),
		data.NewField("timeEnd", nil, ends),
		data.NewField("title", nil, titleOf),
		data.NewField("text", nil, texts),
		data.NewField("tags", nil, tags),
		data.NewField("entity", nil, entities),
	)
}

// annotationTags is a note's tags as "key=value" (just "key" for a tag without a value), sorted; a comma in a tag
// would split it in Grafana, so it becomes a semicolon.
func annotationTags(tags map[string]string) []string {
	out := make([]string, 0, len(tags))
	for k, v := range tags {
		t := k
		if v != "" {
			t = k + "=" + v
		}
		out = append(out, strings.ReplaceAll(t, ",", ";"))
	}
	sort.Strings(out)
	return out
}
