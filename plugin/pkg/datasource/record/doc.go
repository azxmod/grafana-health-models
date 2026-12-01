// Package record is the datasource's side of the app recorder (pkg/features/recorder): the queries that read a source's own
// history so the app can copy it into its database. Only a source that keeps its history itself
// (healthmodels.HistoryCopier) answers; what is read is the source's, never the plugin's record.
//
// Start here: record.go (Views, Handlers; recordModels lists the models of such sources, recordEntities their
// entities and relationships, recordHistory an entity's or a signal's history from a start time).
//
// Must not import: the other views, the datasource package, the app's layers (pkg/app, platform, notify, channels, features), any source.
//
// Invariants: a model whose source records its own history (custom models) is refused, not read. Nothing is
// downsampled or clamped here: the recorder copies what the source has.
package record
