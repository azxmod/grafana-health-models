package maintenance

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
)

// maintenanceTags are the Grafana annotation's tags: the convention of the custom models' notes (azx-model, azx-entity)
// plus kind=maintenance and the window's ID.
func maintenanceTags(w records.Window) []string {
	tags := []string{"kind=maintenance", "azx-window:" + w.ID}
	for _, t := range w.Targets {
		tags = append(tags, custom.ModelTagPrefix+t.Name())
		for _, e := range t.Entities {
			tags = append(tags, custom.EntityTagPrefix+e.Name)
		}
	}
	return slices.Compact(slices.Sorted(slices.Values(tags)))
}

// annotationText is the annotation's text: "Maintenance <name>: <reason>".
func annotationText(w records.Window) string { return w.Label() }

// annotate writes the window as a Grafana annotation region (time to timeEnd) and returns its ID; best effort: a
// failure is returned for the caller to show, the window works without it.
func (s *Windows) annotate(ctx context.Context, w records.Window) (int64, error) {
	if s.grafana == nil {
		return 0, fmt.Errorf("the plugin has no Grafana access (service account), so no annotation was written")
	}
	text := annotationText(w)
	body := map[string]any{"time": w.Start.UnixMilli(), "timeEnd": w.End.UnixMilli(), "text": text, "tags": maintenanceTags(w)}
	var out struct {
		ID int64 `json:"id"`
	}
	if err := s.grafana.Do(ctx, http.MethodPost, "/api/annotations", body, &out); err != nil {
		return 0, fmt.Errorf("writing the annotation: %w", err)
	}
	return out.ID, nil
}

// reannotate moves the annotation region's end (a window ended early).
func (s *Windows) reannotate(ctx context.Context, w records.Window) error {
	if s.grafana == nil || w.Annotation == 0 {
		return nil
	}
	return s.grafana.Do(ctx, http.MethodPatch, fmt.Sprintf("/api/annotations/%d", w.Annotation), map[string]any{"timeEnd": w.End.UnixMilli()}, nil)
}

// reannotateFully brings the annotation up to the edited window (its times, text and tags); a window without one gets
// one now.
func (s *Windows) reannotateFully(ctx context.Context, w records.Window) error {
	if s.grafana == nil {
		return nil
	}
	if w.Annotation == 0 {
		id, err := s.annotate(ctx, w)
		if err != nil {
			return err
		}
		if ok, serr := s.n.Records().SetAnnotation(w.ID, id); serr != nil || !ok {
			// Deleted meanwhile (or not saved): the annotation has no window
			w.Annotation = id
			_ = s.unannotate(ctx, w)
			return serr
		}
		return nil
	}
	text := annotationText(w)
	body := map[string]any{"time": w.Start.UnixMilli(), "timeEnd": w.End.UnixMilli(), "text": text, "tags": maintenanceTags(w)}
	return s.grafana.Do(ctx, http.MethodPatch, fmt.Sprintf("/api/annotations/%d", w.Annotation), body, nil)
}

// Forgotten brings the annotations up to date after a gone model's targets were taken out of the windows: the ones that
// lost a target get their tags, the ones that went lose their annotation (best effort, logged).
func (s *Windows) Forgotten(ctx context.Context, trimmed, removed []records.Window) {
	for _, w := range trimmed {
		if err := s.reannotateFully(ctx, w); err != nil {
			log.DefaultLogger.Warn("Updating a maintenance window's annotation failed", "error", err)
		}
	}
	for _, w := range removed {
		if err := s.unannotate(ctx, w); err != nil {
			log.DefaultLogger.Warn("Removing a maintenance window's annotation failed", "error", err)
		}
	}
}

// unannotate removes the window's annotation.
func (s *Windows) unannotate(ctx context.Context, w records.Window) error {
	if s.grafana == nil || w.Annotation == 0 {
		return nil
	}
	return s.grafana.Do(ctx, http.MethodDelete, fmt.Sprintf("/api/annotations/%d", w.Annotation), nil, nil)
}
