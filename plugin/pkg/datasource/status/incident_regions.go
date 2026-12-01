package status

import (
	"context"
	"fmt"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/core/incidents"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// incidentRegions is the model's incidents (or the entity's) in the time range as annotation regions, from the time
// each fired to the time it ended (the time range's end while it is open), on the entity's row: the bands the
// dashboards draw over their timelines. A source without alerts gives an empty frame.
func (d *Views) incidentRegions(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	alerts, err := d.Opt().Alerts(ctx, q.ModelID, q.Entity, dq.TimeRange.From, dq.TimeRange.To)
	if err != nil && !core.IsNotSupported(err) {
		return nil, err
	}
	rows := incidents.Rows(ctx, d.AppHTTP, d.Grafana, q.ModelID, alerts, dq.TimeRange.From, dq.TimeRange.To)
	return data.Frames{annotationsFrame(incidentNotes(rows, dq.TimeRange.To, time.Now()))}, nil
}

// incidentNotes are the incident rows as regions; an open one ends at the time range's end, but not after now.
func incidentNotes(rows []healthmodels.Alert, rangeEnd, now time.Time) []healthmodels.Annotation {
	notes := make([]healthmodels.Annotation, 0, len(rows))
	for _, a := range rows {
		end := rangeEnd
		if end.After(now) {
			end = now
		}
		text := "Incident " + a.Severity
		if a.Resolved != nil {
			end = *a.Resolved
		} else {
			text += ", open"
		}
		if a.Incident > 0 {
			text = fmt.Sprintf("Incident #%d, %s", a.Incident, a.Severity)
		}
		if end.Before(a.Fired) {
			end = a.Fired
		}
		notes = append(notes, healthmodels.Annotation{Time: a.Fired, TimeEnd: end, Entity: a.EntityName,
			Title: "Incident", Text: text, Tags: map[string]string{"incident": "", "severity": a.Severity}})
	}
	return notes
}
