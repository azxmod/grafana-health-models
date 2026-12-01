// Package models serves a model's settings and ownership: GET and PUT model?id= (alerts source,
// notifications and the subscription rows, each box saved on its own) and POST model/owner?id= (take, release, set),
// and prunes the entries of models that are gone from the model list.
//
// The handlers are thin: they decode, check who may do it, run operations.Stale and answer. How a change alters the
// model (the settings, a subscription row, an owner action, the change text and lastChange) is pkg/platform/changes
// (ApplyModel, ApplyOwner), the one place those rules live.
//
// Start here: api.go (API: its dependencies, MayMaintain, the reply of GET model and the PUT), save.go (the request
// of a save and what it replaces), stale.go (the checks of a save against the model as it is now, and the 409),
// owner.go (the owner actions' access and checks), listed.go (is the model in the model list, read through Grafana's query API) and
// prune.go (Prune: a model entry is stamped missingSince when its own source, listing completely, lacks the model,
// and removed 30 days later with what the records keep of it).
//
// Must not import: pkg/app, the team handlers, pkg/datasource, pkg/engine/sources. A Teams channel override is checked
// through the injected ValidChannel, the records' part of a removal is the injected Forget.
//
// Invariants:
//   - A save names what it changes (a setting, one team's row) and the revision it read; operations.Stale refuses it
//     with 409 (reply.SendConflict, the model as it is now and who changed it) only when the revision differs and the
//     part it replaces is not what the page read.
//   - Access is checked against the owner as it is under the operations' lock, so a change can't land on a model
//     just given away.
//   - Taking a model needs it in the model list: an ID only the caller made up never gets an entry.
//   - Only a complete model list counts for pruning: every source answered, and a model is judged by its own source.
//     A partial or failed read changes nothing.
package models
