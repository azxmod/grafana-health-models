package format

import (
	"strings"
	"unicode"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// SourceKey is the key of the custom source (healthmodels.Keyer): a nests.source of it, or none, names a custom model.
const SourceKey = "custom"

// customNest is the nesting of another custom model, nil when its names don't validate.
func (p *parser) customNest(np string, n *FileNests) *healthmodels.Nesting {
	if n.ModelID != "" {
		p.errorf(key(np, "modelId"), "only for a model of another source (set source)")
	}
	ok := p.name(key(np, "model"), n.Model)
	if n.Entity != "" {
		ok = p.name(key(np, "entity"), n.Entity) && ok
	}
	if !ok {
		return nil
	}
	return &healthmodels.Nesting{ModelID: Prefix + n.Model, Entity: n.Entity}
}

// externalNest is the nesting of the root of a model of another source, named by its name there or by its ID. The
// source's key is not checked against the sources there are: a source that isn't there makes the entity Unknown, as
// a missing model does.
func (p *parser) externalNest(np string, n *FileNests) *healthmodels.Nesting {
	ok := p.name(key(np, "source"), n.Source)
	if n.Entity != "" {
		p.errorf(key(np, "entity"), "a model of another source is nested by its root: leave entity out")
		ok = false
	}
	switch {
	case n.Model != "" && n.ModelID != "":
		p.errorf(key(np, "modelId"), "name the model by model or by modelId, not both")
		ok = false
	case n.ModelID != "":
		if len(n.ModelID) > 1000 || strings.ContainsFunc(n.ModelID, unicode.IsControl) {
			p.errorf(key(np, "modelId"), "should be the model's ID on one line")
			ok = false
		}
	case n.Model == "":
		p.errorf(key(np, "model"), "required (or modelId)")
		ok = false
	}
	if !ok {
		return nil
	}
	nest := &healthmodels.Nesting{Source: n.Source, ModelID: n.ModelID}
	if n.ModelID == "" {
		nest.Name = n.Model
	}
	return nest
}

// External is the nesting of the entity when it nests the root of a model of another source; ok is false for an
// entity that nests none or a custom model (Nested).
func (m *Model) External(entity string) (n healthmodels.Nesting, ok bool) {
	for _, e := range m.Entities {
		if e.Name == entity && e.Properties.Nests != nil && e.Properties.Nests.Source != "" {
			return *e.Properties.Nests, true
		}
	}
	return healthmodels.Nesting{}, false
}
