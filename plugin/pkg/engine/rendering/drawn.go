package rendering

import (
	"context"
	"log/slog"
	"time"
)

// RecordImage counts, keeps and logs one finished image of a card's graph, drawn by the app and uploaded: how long
// the drawing took, how big the PNG is, and what went wrong (err: the drawing or the upload failed; a ctx that ended
// is OutcomeCanceled). It feeds the same metrics, the same list of the last 100 and the same Diagnostics line as a
// render did, so the Diagnostics page's Rendering tab shows the drawing times.
func RecordImage(ctx context.Context, model, entity, theme string, took time.Duration, size int, err error) {
	r := Record{At: time.Now().UTC(), Model: model, Entity: entity, Theme: theme, Outcome: OutcomeOK, Duration: took, Bytes: size}
	if err != nil {
		r.Outcome = OutcomeError
		if ctx.Err() != nil {
			r.Outcome = OutcomeCanceled
		}
		r.Error = err.Error()
	}
	rendersTotal.WithLabelValues(r.Outcome).Inc()
	if took > 0 {
		durationHist.WithLabelValues(r.Outcome).Observe(took.Seconds())
	}
	recent.add(r)
	slog.Info("Image", "model", model, "entity", entity, "theme", theme, "outcome", r.Outcome,
		"drawSeconds", took.Seconds(), "bytes", size, "error", r.Error)
}
