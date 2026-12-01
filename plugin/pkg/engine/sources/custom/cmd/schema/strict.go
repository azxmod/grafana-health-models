package main

import (
	"fmt"
	"slices"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
	"github.com/invopop/jsonschema"
)

// tagNames: a tag needs a name that isn't blank (its values are text, see loosen).
func tagNames(s *jsonschema.Schema) {
	s.PropertyNames = &jsonschema.Schema{Pattern: `\S`}
}

// buildStrict is the schema before loosen: one type per field, which the field reference shows.
func buildStrict() (*jsonschema.Schema, error) {
	r := &jsonschema.Reflector{FieldNameTag: "yaml", DoNotReference: true, RequiredFromJSONSchemaTags: true}
	root := r.Reflect(&format.File{})
	root.ID = schemaID
	root.Title = "AzX Health Models custom health model"
	g := &gen{root: root}

	for path, d := range descriptions {
		s := g.at(path)
		if s == nil {
			return nil, fmt.Errorf("description for %q: no such field in format.File", path)
		}
		s.Description = d
	}
	one := uint64(1)

	// The model
	g.at("apiVersion").Const = format.APIVersion
	g.at("kind").Const = format.Kind
	g.at("name").Pattern = namePattern
	root.Required = []string{"apiVersion", "kind", "name", "entities"}
	g.at("entities").MinItems = &one
	tagNames(g.at("tags"))

	// Entities
	g.at("entities[]").Required = []string{"name"}
	g.at("entities[].name").Pattern = namePattern
	g.at("entities[].icon").Examples = iconNames
	g.at("entities[].resourceType").Examples = []any{"Microsoft.Sql/servers", "AWS::S3::Bucket", "storage.googleapis.com/Bucket"}
	g.setEnum("entities[].impact", healthmodels.Impacts, impactDescriptions)
	g.at("entities[].impact").Default = "Standard"
	g.at("entities[].healthObjective").ExclusiveMinimum = "0"
	g.at("entities[].healthObjective").Maximum = "100"
	tagNames(g.at("entities[].tags"))
	for _, state := range []string{"degraded", "unhealthy"} {
		base := "entities[].alerts." + state
		g.at(base).Required = []string{"severity"}
		g.setEnum(base+".severity", healthmodels.AlertSeverities, severityDescriptions)
	}
	if err := g.dependencies(); err != nil {
		return nil, err
	}

	// Signals
	g.at("entities[].signals[]").Required = []string{"name", "datasource", "query", "evaluationRules"}
	g.at("entities[].signals[].name").Pattern = namePattern
	g.at("entities[].signals[].datasource").Required = []string{"uid"}
	g.at("entities[].signals[].datasource.uid").Pattern = `\S`
	q := g.at("entities[].signals[].query")
	q.Type, q.AdditionalProperties, q.MinProperties = "object", nil, &one
	g.setEnum("entities[].signals[].reducer", format.Reducers, reducerDescriptions)
	g.at("entities[].signals[].reducer").Default = format.Reducers[0]

	ri := g.at("entities[].signals[].refreshInterval")
	ri.Type = ""
	ri.AnyOf = []*jsonschema.Schema{
		enumSchema(format.Values(format.RefreshIntervals), format.Descriptions(format.RefreshIntervals)),
		{Type: "string", Pattern: durationPattern, MinLength: &[]uint64{3}[0], Not: &jsonschema.Schema{Pattern: `T$`},
			Description: "Any ISO 8601 duration of at least 10 seconds."},
	}

	g.at("entities[].signals[].evaluationRules").AnyOf = []*jsonschema.Schema{
		{Required: []string{"degradedRule"}}, {Required: []string{"unhealthyRule"}}}
	for _, rule := range []string{"degradedRule", "unhealthyRule"} {
		base := "entities[].signals[].evaluationRules." + rule
		g.at(base).Required = []string{"operator", "threshold"}
		g.setEnum(base+".operator", format.Values(format.Operators), format.Descriptions(format.Operators))
	}

	// Relationships
	g.at("relationships[]").Required = []string{"parent", "child"}
	for _, f := range []string{"parent", "child"} {
		g.at("relationships[]." + f).Pattern = namePattern
	}
	return root, nil
}

// build is the schema as the file is checked: strict, then loosened to accept what the parser does.
func build() (*jsonschema.Schema, error) {
	root, err := buildStrict()
	if err != nil {
		return nil, err
	}
	loosen(root, false)
	return root, nil
}

// loosen makes the schema accept what the parser does: an explicit null is "not set" for every optional field, and
// a bare number or boolean in a text field is read as its text. Required fields stay non-null, and enums and
// constants stay strict (a number can't be one of their values). Patterns only apply to strings, so a bare number
// passes a name's pattern where the parser would reject it: parser-only.
func loosen(s *jsonschema.Schema, optional bool) {
	switch {
	case s.Enum != nil:
		if optional {
			inner := &jsonschema.Schema{Type: s.Type, Enum: s.Enum, Extras: s.Extras}
			s.Type, s.Enum, s.Extras = "", nil, nil
			s.AnyOf = []*jsonschema.Schema{{Type: "null"}, inner}
		}
	case s.Const != nil:
	case s.Type == "" && s.AnyOf != nil:
		if optional {
			s.AnyOf = append(s.AnyOf, &jsonschema.Schema{Type: "null"})
		}
	case s.Type != "":
		types := []string{s.Type}
		if s.Type == "string" {
			types = []string{"string", "number", "boolean"}
		}
		if optional {
			types = append(types, "null")
		}
		if len(types) > 1 {
			if s.Extras == nil {
				s.Extras = map[string]any{}
			}
			s.Type, s.Extras["type"] = "", types
		}
	}
	if s.Properties != nil {
		for pair := s.Properties.Oldest(); pair != nil; pair = pair.Next() {
			loosen(pair.Value, !slices.Contains(s.Required, pair.Key))
		}
	}
	if s.Items != nil {
		loosen(s.Items, false)
	}
	if s.AdditionalProperties != nil {
		loosen(s.AdditionalProperties, true) // a map's values, a tag's
	}
}

// dependencies adds the roll-up's rules: the type decides which other fields are needed or allowed.
func (g *gen) dependencies() error {
	d := g.at("entities[].dependencies")
	d.Required = []string{"aggregationType"}
	g.setEnum("entities[].dependencies.aggregationType", healthmodels.AggregationTypes, aggregationDescriptions)
	g.setEnum("entities[].dependencies.unit", format.Values(format.AggregationUnits), format.Descriptions(format.AggregationUnits))
	for _, t := range []string{"degradedThreshold", "unhealthyThreshold"} {
		g.at("entities[].dependencies." + t).Minimum = "0"
	}
	g.at("entities[].dependencies.ignoreUnknown").Default = true

	isType := func(types ...any) *jsonschema.Schema {
		return &jsonschema.Schema{Type: "object", Properties: orderedProps("aggregationType", &jsonschema.Schema{Enum: types}),
			Required: []string{"aggregationType"}}
	}
	// has: the field is set (an explicit null is not)
	has := func(f string) *jsonschema.Schema {
		return &jsonschema.Schema{Required: []string{f}, Properties: orderedProps(f, &jsonschema.Schema{Not: &jsonschema.Schema{Type: "null"}})}
	}
	percentage := &jsonschema.Schema{Type: "object", Properties: orderedProps("unit", &jsonschema.Schema{Const: "Percentage"}), Required: []string{"unit"}}
	percentMax := &jsonschema.Schema{Properties: orderedProps(
		"degradedThreshold", &jsonschema.Schema{Maximum: "100"},
		"unhealthyThreshold", &jsonschema.Schema{Maximum: "100"})}
	d.AllOf = []*jsonschema.Schema{
		{If: isType("WorstOf", "BestOf"), Then: &jsonschema.Schema{
			Not: &jsonschema.Schema{AnyOf: []*jsonschema.Schema{has("degradedThreshold"), has("unhealthyThreshold"), has("unit")}}}},
		{If: isType("MinHealthy", "MaxNotHealthy"), Then: &jsonschema.Schema{
			AllOf: []*jsonschema.Schema{has("unit")}, AnyOf: []*jsonschema.Schema{has("degradedThreshold"), has("unhealthyThreshold")}}},
		{If: percentage, Then: percentMax},
	}
	return nil
}
