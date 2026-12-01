// Package custom is the source for custom health models (docs/contributing/design/custom-health-models.md): models defined in
// YAML files in a directory, one model per file, with signals on any Grafana datasource. The file format is the
// format subpackage; the evaluator that gives the models their states and history is the evaluator subpackage.
//
// Start here: source.go (Source: IDs and reads), load.go (reading the directory), stored.go (the models made through the API), evaluations.go (Evaluations: what
// the source reads from the evaluator, and its wire form), served.go (what the source serves: the entities with
// their evaluated states, and the alerts), annotations.go (the notes: Grafana annotations tagged azx-model:<name> and
// azx-entity:<name>, read through AnnotationReader; the evaluator's own state changes are not notes).
//
// Must not import: pkg/datasource, pkg/app, pkg/engine/sources/azure, its evaluator subpackage (which imports it).
//
// Invariants:
//   - The directory is custom_models_dir in the datasource's and the app's ini sections (DirEnv); unset: no custom
//     source. Files are read again when changed (looked at Rescan, 10 s, after the last look; links followed). A
//     file with errors isn't loaded: it's a modelStatus row (InvalidDefinitions) and a log warning.
//   - The history is in the plugin's database (the evaluator's store, pkg/app); how long it is kept is the app's
//     historyRetention setting, which the source doesn't know: it has no Retention of its own.
//   - An entity can nest another model (healthmodels.Nester: the entity's nests field). Models that nest each other
//     in a ring (format.NestingCycles) are refused at load, as invalid definitions; a nested model that isn't there
//     is not an error, its entity is Unknown. The nesting entity's served signals have the nested signal
//     (nestedhealthmodel-<entity>), which the evaluator's states carry and whose history is the nested entity's.
//   - An entity can nest the root of a model of another source (nests.source). The evaluator finds the model by its
//     name (EntityStatus.NestedModel, one place for the state and the graph); the served entity carries that ID
//     (withNestedModel), so NestedModel answers from it and the graph opens the model like a custom one. The datasource
//     gives the source a Remote (remote.go) that reads the root's recorded history: the history of an entity that is
//     only the nested model, and Unknown from EntityStatus.NestedSince, while the model can't be read. Not found, or no
//     Remote: NestedModel is "" and the entity is Unknown (the evaluator says why).
//   - Models made through the API (docs/reference/custom-models-api.md) are served next to the folder's: StoredModels (SetStored) gives
//     them as JSON, parsed with format.Parse as the file api/<name> (ParseStored), read again with the folder (Rescan). The
//     folder wins a name: the stored model is then an invalid definition. Without a folder (dir "") only they are served; a
//     failed read of them keeps the last one (logged once until a read works). Before the first read they are unknown, not
//     none, and only they: the folder's models are listed, read and evaluated meanwhile; a model that is not in the folder is
//     ErrStoredUnknown; InvalidDefinitions carries the note "the models made through the API are not read yet: <why>" (so
//     Diagnostics and Health models show it); the evaluator's Step skips only them. FiredAlerts is one list for every model, so
//     it fails with ErrStoredUnknown (the firing rule's execErrState is KeepLast: every alert keeps its state) until
//     storedGrace (5 min) after the first try, then serves the folder's with the note as the only sign. The app answers a
//     known empty list when it has no database. The read is made outside the source's lock, one at a time, with the caller's
//     context (the datasource's Grafana access is in it). FolderFiles says which names the files define (the API refuses those).
//   - IDs are "custom/<name>" (format.Prefix), whichever store a model is in.
//   - Every Grafana replica reads the same states: the evaluating instance saves them in the plugin's database and the
//     others answer from there (evaluator doc).
//   - Without evaluations (Source.SetEvaluations) every state is Unknown and there's no history. A model's states
//     show once every signal has a result (ErrNotReady before; an error, not ErrNotReady, when the store can't be read
//     or the app doesn't have the model).
//   - FiredAlerts is every entity that is Degraded or Unhealthy now and has alerts for that state (the entity's alerts: in the file, its severity), with Alert.NoSourceLinks; no acknowledging
//     (states.StateAlerts).
package custom
