// Package maintenance is the maintenance window as a domain type: planned work on targets (all entities of a model,
// or chosen ones and everything below them in the model's graph), what a window covers, its status, and the rule of a
// repeating window with the occurrences it works out. The app plugin owns the windows (pkg/features/maintenance
// holds the notifications of what they cover back); the datasource reads them to show the badge and the band.
//
// Start here: window.go (Window, Target, Covers, Entities, Descendants), repeat.go (Repeat: Validate, Next).
//
// Must not import: pkg/engine/healthmodels or any other package of the plugin; the standard library only. Model IDs are
// opaque.
//
// Invariants: a window covers an entity when a target names its model without entities, or lists the entity or an
// ancestor of it; the graph is read only when a target needs it (Covers takes a function). A repeating window's
// Start and End are its current occurrence; the occurrences are worked out from the rule when they are due, in the
// rule's location's wall-clock time, never stored as a list.
package maintenance
