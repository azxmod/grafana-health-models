// Package settled is the app's resource for the settled reads: what a source returned for a time window that has
// ended long enough ago for late points to be in, kept in the plugin's database (hm_settled, pkg/engine/db) so the
// source is not asked for it again (docs/contributing/design/database.md#settled-reads). The datasource reads and writes it as its
// managed service account (pkg/datasource/appdata, settled.go); the engine's reader that decides what is asked is
// healthmodels.ReadSettled.
//
// Start here: resource.go (Register: GET settled, PUT settled), types.go (the wire shapes).
//
// Must not import: another feature, pkg/app, pkg/datasource, a source.
//
// Invariants:
//   - Only the datasource's service account may read or write (access.DatasourceAccount): a stored window is the
//     reply of a source, and a viewer must not be able to plant one.
//   - A window is one row written whole; PUT stores all its windows or none, and a window already stored keeps its body (so any replica may write: it is exempt from the one-writer rule).
//   - The window's key says everything its reply depends on (source, model, entity, signal, kind, version); the
//     resource doesn't interpret the body.
package settled
