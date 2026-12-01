// Package dsroute is how the app reads through several AzX Health Models datasources: the union of their model lists and
// the route of each model to the one datasource that owns it (docs/contributing/design/azure-source.md, "Several datasources").
//
// Start here: resource.go (Register: GET routes?datasource=, the models a datasource owns, which its alert rules' queries
// ask for), router.go (Router: Route, Problems, Datasources; the background read of every datasource's model list),
// order.go (Order, Routes: the pure route), union.go (ModelLists, ModelListsAllowEmpty, QueryFramesAll), gone.go (Router.Gone: Grafana no longer lists a datasource), modellist.go (ModelList: the model list's frames as typed rows, Partial, Failed, Unjudged, Find; every reader of the list decodes it here and states its own policy for a partial one).
//
// Must not import: the app's other packages but pkg/platform/grafana, pkg/engine/frames and pkg/engine/ids.
//
// Invariants:
//   - A model's owner is the first datasource, in Order (the provisioned one, then by UID), whose list has it: no
//     health, time or process state in it, so the same lists give the same routes after a restart or in another instance.
//   - A datasource that fails or says its list is partial, or lists no model for fewer than keepMissing reads in a row, keeps the models it listed before (and, on the first read
//     after a start, those the poll stored: Seed), so a blip or a restart doesn't move a model. A datasource missing from
//     Grafana's list for fewer than keepMissing reads in a row is kept too.
//   - The routes are read at most once a minute, in one background read at a time under a context of its own; only the
//     first question waits for them. A failed first read leaves the routes empty (the provisioned datasource owns
//     everything) until the next minute.
//   - The union (ModelLists) is partial when a datasource can't be queried, says its list is partial or lists no model;
//     a reader that judges a model gone or unknown from it must not, then.
package dsroute
