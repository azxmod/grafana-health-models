// Package healthmodels is the health model every source returns: entities, relationships, signals, states and
// history, in the schema of Azure Monitor health models (https://learn.microsoft.com/rest/api/health-models/),
// which custom models share (docs/contributing/design/custom-health-models.md). It has the Source interface the datasource reads through,
// and what doesn't depend on a source: formatting and the azx-* tags. What health states do (roll-ups, health
// objectives, downsampling, state alerts) is in the states subpackage.
//
// Start here: source.go (Source and its optional interfaces: alerts, acknowledging, Resource Health, tenants,
// signal definitions, entity resources, annotations (Annotator), nested models (Nester), the connection test, DefinitionChecker, DefinitionReader and Stamper (what the references index reads),
// HasAlertsChoice), sources.go (Sources), model.go (the types and history points), recorded.go (the plugin's own record of the history, and the poll's snapshots: Polled, Snapshots), settled.go (what a source returned for a time that has settled, kept in the plugin's database: SettledStore, ReadSettled, ReadSettledRuns; settled_memory.go is one in memory for tests), alerts.go (Alert, its
// origins, ClampLabel), format.go, tags.go, nested.go, failingpath.go (ExpandNested: the nested models opened along
// the failing path below an entity, cycle-safe and limited to the nesting depth, with "+N more" past it).
//
// Must not import: any source (pkg/engine/sources/...), pkg/datasource, the rest of the engine (state, notify, channels), pkg/platform, pkg/features, pkg/app, its states subpackage. Resource type names and
// icons are the resourcetypes subpackage's (shipped catalogs, Lookup); which models reference which (main and shared models) is the references subpackage's.
//
// Retention (retention.go) is the source's: Retainer says how far back its history goes (Azure 30 days; custom none of its own: the
// plugin's database keeps its history), 0 no limit; recorded.go is the plugin's own record of the history (HistoryCopier: a source
// that keeps its history itself, which the app copies into its database; RecordedHistory: reading it back); LookBack bounds what is open or firing to 30 days, HistoryFrom says where a range runs past the history.
//
// Invariants: model IDs say their source, and nothing outside pkg/engine/sources takes one apart. Sources (every source,
// itself a Source) routes a read to the first source whose Owns claims the ID (Azure: anything starting with "/";
// custom: "custom/<name>"; model and alert IDs, so the forms mustn't overlap); an unowned ID is "no source for
// health model …" (or "… for alert …"). Model names come from the source (Model.Name, or ModelName(id) for an ID not listed, e.g. a
// nested model). Models lists every source's: a failed source is a SourceError among the others' models. A commitment
// is an entity with a health objective, the model's root left out (IsCommitment; documented in docs/get-started/concepts.md): no
// tag is read. Whether a model's cards are posted is the app's Notifications setting.
package healthmodels
