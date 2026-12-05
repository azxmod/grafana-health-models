// Package core is what the datasource's views share: the query model, the environment they read through (Env:
// the sources, the app's settings and maintenance windows), the sources' optional features, the frame helpers and
// the reads more than one view makes.
//
// Start here: query.go (Query, ParseQuery, the query types and formats), env.go (Env, Handler, SettingsGetter,
// WindowsReader; Settings, ListModels, Children, StateTimes), source.go (Optional: the features only some sources
// have, on the source that owns the ID; ErrNotSupported, NestedRef), frames.go (the frame helpers, StateColors, SignalThresholds),
// explore.go (signals' links to Explore on the datasource's Azure Monitor datasource setting, WithDefinitions), maintenance.go
// (ModelWindows, MaintenanceNotes for the band, MaintenanceUntil for the badge, MaintenanceIntervals for the time windows cover, ObjectiveGaps and LeftOut for the time a custom model's objectives leave out), links.go (Azure portal links),
// graceperiod.go (NotReadyTracker: how long a source may answer "not ready").
//
// Must not import: the views (graph, history, alerts, status) or the datasource package, the app's layers (pkg/app, platform, notify, channels, features), any source.
//
// Invariants: a view embeds *Env and reads only through it, so every view works with any source. Optional calls a
// feature on the source that owns the model (or alert) ID; a source without it returns ErrNotSupported, which the
// views leave out rather than show. ListModels keeps the sources that work and logs the others; only when none can
// list is it an error. Maintenance windows are the app's (pkg/engine/notify): a failed read is no windows, never an
// error. The grace period is max(3 checks, 2 minutes) of the datasource's checkInterval.
package core
