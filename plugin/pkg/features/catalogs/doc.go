// Package catalogs serves the Resource types page's resources (docs/contributing/design/resource-types.md): GET resource-types
// (every catalog: shipped rows, the organization's changes, the effective rows), GET resource-types/{name}.yaml, PUT
// and DELETE resource-types/{name} and POST resource-types/{name}/upload (?preview=1). Everyone signed in reads;
// Grafana Admins write.
//
// Start here: api.go (API and its handlers; storeCatalog is the one save; the rules are changes.ApplyCatalog).
//
// Must not import: pkg/app, pkg/datasource, pkg/engine/sources.
//
// Invariants:
//   - The operations' catalogs keep the organization's changes only, one document per catalog, as the difference from
//     the shipped rows (all rows for custom); the shipped rows are the plugin's.
//   - A save sends the revision it read (?rev=) and, for a page's save, the changes it read (base): it lands on top of
//     a newer revision when the rows it changed are not rows someone else changed since, else 409 with the catalog as
//     it is now. An upload or a reset replaces all changes.
//   - A write that changes nothing leaves the last change as it was.
package catalogs
