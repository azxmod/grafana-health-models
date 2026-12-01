// Package customeval runs the custom health models' evaluator in the app and serves what the datasource reads from it
// (docs/contributing/design/custom-health-models.md): the app's service account may query datasources and write annotations, the
// nested datasource's may not.
//
// Start here: customeval.go (New builds the evaluator over the model files and Grafana's query API; Register serves
// GET custom/status, custom/states and custom/history; RegisterAnnotations serves custom/annotations), remote.go (Remote:
// reads the root states of the models of other sources that custom entities nest, through the datasource's nestedRoot query), store.go (the
// evaluator's Store in the plugin's database).
//
// Must not import: pkg/app, pkg/engine/state, pkg/engine/notify, pkg/datasource. It reads the database through a func that
// may still be opening (dbsetup's Handle), and Grafana through pkg/platform/grafana.
//
// Invariants:
//   - The caller runs the evaluator only while the instance holds the state (one evaluator at a time); the
//     resources only read. The evaluator saves each ready model's current states in the plugin's database
//     (hm_snapshots, kind custom-states: dbStore.SaveStates), so on an instance that does not evaluate, a second
//     Grafana replica, the same resources answer from there (evaluator.States) while they are fresh.
//   - A model not evaluated yet answers 409 (custom.ErrNotReady), which the datasource tells from a failure.
//   - custom/status shows server paths and is for org Admins only; the other reads are for everyone who can use the
//     app, as the states are on every dashboard.
//   - Changes are stored once: the same one again (an overlapping instance, a retried write) stores nothing; with
//     no database yet the evaluator keeps its changes and tries again.
package customeval
