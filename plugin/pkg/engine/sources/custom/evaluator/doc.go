// Package evaluator gives custom health models their states and history (docs/contributing/design/custom-health-models.md,
// "Evaluator"): every signal's datasource query runs on its refresh interval, the result goes through the signal's
// reducer and rules, states roll up the model's relationships, and every change of a signal's or an entity's state is
// stored. It runs in the app; the datasource reads it over HTTP (custom.Evaluations).
//
// Start here: evaluator.go (Evaluator, NewEvaluator, the loop: Run, Step), signals.go (runSignal: one signal's query), store.go (Querier, Change, Store: what
// it's given), evaluate.go (the state computation, Reduce), reads.go (States, EntityHistory, SignalHistory: the
// custom.Evaluations it implements), status.go (Status, for the app's Configuration page).
//
// Must not import: pkg/datasource, pkg/app, pkg/engine/sources/azure. It queries datasources and stores changes through
// what it's given (Querier, Store), so the app decides how (it queries through Grafana and stores in its database).
//
// Invariants:
//   - Signals without a refreshInterval of their own run at the default interval (SetDefaultInterval: the app's
//     customDefaultInterval; format.DefaultInterval otherwise); SetMaxInterval caps every interval.
//   - A model's states are ready once every signal has a result since the start (custom.ErrNotReady before); an
//     error, not ErrNotReady, when the store can't be read or the model isn't loaded.
//   - A Store that is also a StateStore keeps the ready models' current states where every instance reads them: the
//     evaluating instance saves them when they changed and at least every statesRefresh (30 s). An evaluator that is
//     not ready (a replica that doesn't evaluate, a new holder in its first round) answers States from the saved
//     ones while they are at most StatesStaleAfter (2 min) old, the signals' last results in SignalHistory and the
//     Configuration page's Ready too; older or none: ErrNotReady. Run forgets what it evaluated when it ends (Reset).
//   - A nesting entity (nests) counts its nested entity's state as one more signal. A nested model settles before the
//     models that nest it, and a nesting model isn't ready while a nested one that is loaded has no states; a
//     nested model that isn't loaded makes the entity Unknown (the nested signal's error says why).
//   - An entity that nests the root of a model of another source (nests.source) takes that root's state from a Remote
//     (external.go). The read runs on its own every externalEvery, bounded by externalTimeout, never under the lock;
//     an evaluation uses its last result and a model not read yet is not ready. One failed read keeps the last good
//     state (externalGrace reads in a row make it Unknown). A model that isn't there, is ambiguous or can't be read,
//     or an evaluator without a Remote, makes the entity Unknown with the reason; the states carry the model found
//     (NestedModel) and since when it can't be read (NestedSince), and NestingProblems lists those from them for
//     Diagnostics on every replica.
//   - Every change of a signal or an entity is stored once, also across restarts (the previous states are read
//     back from the Store); changes the store refused are kept (at most maxPending) and written again.
//   - The store is told every seenEvery (10 s) that a model is evaluated (Seen). When the evaluator starts and
//     the last mark (Evaluated) is more than resumeGap (30 s) old, the time since is not evaluated: every entity
//     and signal not Unknown gets a change to Unknown at that mark (reason "not evaluated"), before the new
//     states. A store that can't be read leaves the model not ready.
package evaluator
