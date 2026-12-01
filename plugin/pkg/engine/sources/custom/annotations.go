package custom

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// The annotation convention: a person adds a Grafana annotation (the annotation tool on a graph, or the HTTP API)
// with the tags azx-model:<model name> and azx-entity:<entity name>, and it's a note on that entity. Its text is the
// note; its other tags show as tags.
const (
	ModelTagPrefix  = "azx-model:"
	EntityTagPrefix = "azx-entity:"
)

// GrafanaAnnotation is a Grafana annotation as the annotations API gives it.
type GrafanaAnnotation struct {
	// Time is in milliseconds since the epoch.
	Time int64    `json:"time"`
	Text string   `json:"text"`
	Tags []string `json:"tags"`
}

// AnnotationReader reads the Grafana annotations of a model (and entity, "" for all) in [from, to]: the app's
// resource, as the datasource may not read annotations. It may return more than asked for; the source filters.
type AnnotationReader interface {
	GrafanaAnnotations(ctx context.Context, model, entity string, from, to time.Time) ([]GrafanaAnnotation, error)
}

// SetAnnotationReader is where the notes come from. Without it there are none.
func (s *Source) SetAnnotationReader(r AnnotationReader) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.annotations = r
}

// Annotations: the Grafana annotations tagged with the model (and the entity), oldest first.
func (s *Source) Annotations(ctx context.Context, modelID, entityName string, from, to time.Time) ([]healthmodels.Annotation, error) {
	m, err := s.model(ctx, modelID)
	if err != nil {
		return nil, err
	}
	if entityName != "" {
		if _, err := m.Entity(entityName); err != nil {
			return nil, err
		}
	}
	s.mu.Lock()
	r := s.annotations
	s.mu.Unlock()
	if r == nil {
		return nil, nil
	}
	raw, err := r.GrafanaAnnotations(ctx, m.Model.Name, entityName, from, to)
	if err != nil {
		return nil, err
	}
	notes := UserAnnotations(m.Model.Name, entityName, raw)
	titles := map[string]string{}
	for _, e := range m.Entities {
		titles[e.Name] = e.Properties.DisplayName
	}
	for i := range notes {
		notes[i].Title = titles[notes[i].Entity]
	}
	return notes, nil
}

// UserAnnotations keeps the annotations that are notes on the model's entities (the convention above), on the
// entity when one is given, oldest first. The tags other than the convention's are the note's tags: "key=value"
// splits into a key and a value, any other is a key without a value.
func UserAnnotations(model, entity string, raw []GrafanaAnnotation) []healthmodels.Annotation {
	var out []healthmodels.Annotation
	for _, a := range raw {
		var inModel bool
		var ent string
		tags := map[string]string{}
		for _, t := range a.Tags {
			switch {
			case strings.HasPrefix(t, ModelTagPrefix):
				inModel = inModel || t[len(ModelTagPrefix):] == model
			case strings.HasPrefix(t, EntityTagPrefix):
				ent = t[len(EntityTagPrefix):]
			default:
				k, v, _ := strings.Cut(t, "=")
				tags[k] = v
			}
		}
		// The app's maintenance windows (kind=maintenance) are shown by the datasource for every source
		if !inModel || ent == "" || (entity != "" && ent != entity) || tags["kind"] == "maintenance" {
			continue
		}
		out = append(out, healthmodels.Annotation{Time: time.UnixMilli(a.Time).UTC(), Entity: ent, Text: a.Text, Tags: tags})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time.Before(out[j].Time) })
	return out
}
