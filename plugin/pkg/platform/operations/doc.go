// Package operations is the app's stored operations: what people decide and change while running the plugin (a model's
// owner, subscriptions and alerts source, a team's channel and Workflow link, the organization's changes to the resource
// type catalogs), as the types of the documents in the state, the store that reads and writes them, and the revision
// checks of a save. The handlers that serve and save them are in pkg/app (and the packages split from it).
//
// Start here: operations.go (Ops: the three kinds read together, ForNotifier is what the notifier follows of them,
// Shown is GET /operations), store.go (Store: Get, Change and ChangeModel, the load and repair at start, the sealing of
// plain links), recipe.go (opsKinds: one entry per kind of document, read, cloned and diffed by iterating it), diff.go (which documents a change writes and in what order), model.go (Model: a model's settings and
// ownership), team.go (Team: where its cards go, Link, Targets, Destinations), catalog.go (Catalog), tenant.go (Tenant: the name of a tenant),
// stale.go (Stale, StaleError) and mergerows.go (MergeRows: catalog rows a page changed on top of the stored ones).
//
// Must not import: pkg/app, or anything that serves the resources. notify must never import this package: it takes
// notify.Operations, which ForNotifier makes.
//
// Invariants:
//   - The JSON of Model, Team and Catalog is the stored document's format: field names, omitempty and the embedded
//     ownership.Model are never changed without a migration (roundtrip_test.go).
//   - A document has a revision (Ops.Rev) that the pages send back. Change reads and writes under one lock and writes
//     only the documents that differ, in one Batch; a stale write (another instance changed one) writes nothing and
//     the store reads everything again. A save that must be refused returns StaleError (Last: who changed it), which
//     the handlers answer as 409 with the current reply (pkg/platform/reply). Stale refuses only when the revision differs
//     and the part the save replaces is not what the page read.
//   - A replica decodes again only the kinds that changed in the state (Store.refresh: the state's versions per kind).
//   - Writes are ordered for a stop in between (the order of opsKinds): teams first, then catalogs and tenants, then models, removed teams last, so no
//     subscription names a team without a document; the load drops those that do.
//   - Workflow links are sealed with the state encryption key (Store.sealLinks); a link that can't be opened counts as
//     no target and is reported once per team.
package operations
