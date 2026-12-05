// Package resourcetypes names and draws resource types: the catalogs of resource types, each with a name and an
// icon, that the graph's cards show (docs/contributing/design/resource-types.md). The shipped catalogs (azure, aws, gcp) are YAML
// files in catalogs/, embedded in the backend; the organization's changes sit on top of them (the layers), and
// Lookup reads the result as one set.
//
// Start here: catalog.go (the format, Parse, validation, the icon names, CatalogOf), layers.go (Effective, Diff,
// Changes, Counts, Set and Build), lookup.go (Lookup and the fallback name).
//
// Must not import: any source, pkg/engine/healthmodels, pkg/datasource, the rest of the engine (state, notify, channels), pkg/platform, pkg/features, pkg/app. Its users are pkg/app (the Resource types
// resources), pkg/datasource (appdata builds the Set from the app's operations) and the
// sources that name a type.
//
// Invariants: types compare ignoring case and surrounding spaces. A type belongs to exactly one catalog, decided by
// its shape (CatalogOf: Publisher.Service/type is azure, AWS::Service::Resource is aws, service.googleapis.com/Type
// is gcp, the rest custom), so the catalogs are disjoint, Set has no precedence and a catalog refuses a row of
// another one. A catalog has no duplicate type and names only icons in Icons, each of which the panel draws inline
// (src/panel/iconPaths.gen.ts, generated with icons.gen.go by cmd/icons from the SVGs in @grafana/ui; a Jest test holds the two together). The layers: Effective is the shipped rows with the
// changes on top (an edited row keeps the change's name and icon, a hidden one stays as {Type, Hidden}, a change with
// no shipped row is an added row); Diff and Changes keep only the rows that differ from the shipped ones, so a row
// equal to a newer shipped row drops out. Lookup takes the Set's row (nil Set: the shipped rows), else the last
// segment as words and no icon; a hidden row is the fallback too. The JSON Schema of the format is generated from the
// types (cmd/schema, plugin/schemas/resourcetypes-v1.json).
package resourcetypes
