// Package recorder is the poll of a source that keeps its own history (Azure Monitor): each minute it reads every model
// and copies what it read into the plugin's database, so that every model's history and current state are read from
// one place. The history (getHistory and getSignalHistory) goes into hm_history, hm_signal_history and hm_entities
// (pkg/engine/db) and is kept longer than the source keeps it; the source's own snapshot of the model list and of
// each model (entities with states and signals, relationships) goes into hm_snapshots as the source gave it, for the
// datasource to answer the current-state queries from, so the number of viewers doesn't change how often the source
// is called (docs/contributing/design/azure-source.md#the-poll).
//
// Start here: recorder.go (Recorder, Run, Round: a look at every model each minute; Source and Store: what it reads
// and writes; failing.go: the failures it reports, for Diagnostics), copy.go (copyEntity, copySignals: what a round copies for an entity), datasource.go (the Source over the datasource's recordModels, recordEntities and recordHistory
// queries, through Grafana's query API as the app's service account), wiring.go (NewForApp: the recorder over the
// datasource and the app's database, taken at each call because it may still be opening), history.go (RegisterHistory:
// GET history/entity, an entity's recorded history in Azure's getHistory shape, the datasource's read for Azure models),
// snapshots.go (RegisterSnapshots: GET snapshot, the stored snapshot and when it was read, which the datasource's
// Azure source answers the current-state queries from).
//
// Must not import: pkg/datasource, pkg/engine/sources (any source). It knows models, entities, states and points, not where
// they come from; the datasource decides which sources have history to copy. Only history.go and recorder.go use pkg/engine/healthmodels,
// for the shape of a transition in its reply and the kinds of snapshot.
//
// Invariants:
//   - The snapshot is stored as soon as the model is listed, before its history is copied, and replaced each look; the
//     recorder never reads it: its body is the source's own document (ModelList.Snapshots, one per datasource, keyed by its UID; Listing.Snapshot). The models the
//     list no longer has lose theirs. A look that fails to read the model, or to store what it read, is a read failure
//     (readError, Failing's Read, tried again every round; only the history's copy backs off): the snapshot keeps its old read time and the
//     datasource turns the model's states Unknown once that is healthmodels.SnapshotStaleAfter old. A failing model
//     list is Failing under an empty key, with List set.
//   - It runs in the one instance that holds the state (the app starts it with whileHolding); a stop loses nothing
//     that is not in the database: what is due comes from hm_entities (last_seen) and the last stored transitions.
//   - The first look at a model copies Depth (30 days) of every entity; an entity's first_seen is where its copy
//     starts, so a read of a range from there on is answered from the database (history.go).
//   - Each look lists the model's entities (their states, with the signals' states) and reads an entity's history
//     only when its state isn't the recorded one, when the recorder was stopped (last_seen is old) or every
//     Reconcile (30 minutes since hm_entities.reconciled_at, which is in the database: for what changed and changed back between two looks). Reads start Overlap (5 minutes)
//     before the point they continue from; storing is idempotent.
//   - Signals: only the changes of a commitment's signals are stored (a point where the state differs from the one
//     before), with the value at that moment, read from the source's signal history for SignalDepth (24 h) at most,
//     and only when the signal's state isn't the recorded one or the entity's history is read. The value curves stay
//     with the source.
//   - Failing reports the models whose rounds failed (since when, how many in a row, the last error), for Diagnostics.
//   - A model that fails is looked at later (a minute doubled for each failure in a row, up to 15 minutes; 5 for the read of the model), and an
//     entity that fails is not marked as seen, so the next look reads it again from where it was.
package recorder
