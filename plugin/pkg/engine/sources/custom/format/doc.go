// Package format is the custom health model file format (docs/contributing/design/custom-health-models.md): the YAML types,
// their validation, and the vocabulary the schema and the docs list.
//
// Start here: format.go (the file format's types, File and the File* types, Model, Parse, the intervals),
// parse.go (the structure check: unknown fields, wrong kinds, every error with file, line and path), validate.go
// (names, tags, entities, signals and rules), relationships.go (links, duplicates, cycles, the root),
// nesting.go (the nested model of an entity, rings of nesting models, the order nested models settle in),
// vocabulary.go (operators, units, refresh intervals with their descriptions).
//
// Must not import: the custom source (pkg/engine/sources/custom) or its evaluator, pkg/datasource, pkg/app.
//
// Invariants:
//   - The JSON Schema of the files, plugin/schemas/healthmodel-v1.json, is generated from the File* types by
//     ../cmd/schema: renaming them or their yaml tags changes the schema.
//   - Parse returns a model or every error found, never both; a model's ID is Prefix plus its name.
//   - An entity's resourceType is any non-empty text: the resource type catalogs change at run time, so the parser
//     doesn't check it against them; the card falls back to the type's last segment as words and no icon.
//   - A signal's RefreshInterval is empty when the file has none; the evaluator then uses its default interval
//     (DefaultInterval unless the app sets another), which is not part of the signal's definition, so changing it
//     never resets a signal or a state.
package format
