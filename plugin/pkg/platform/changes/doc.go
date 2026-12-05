// Package changes is the rules of a change to the operations' teams and models, as functions of plain data: what to set
// (TeamChange, ModelChange, FollowChange, OwnerChange, CatalogChange, TenantChange), the document as it is now, the checks the caller knows (TeamEnv,
// ModelEnv) and who acts (audit.Auditor). Each Apply function returns the new document with its lastChange stamped and
// what changed in words, or a refusal (pkg/platform/reply: Invalid, Forbidden, and Managed, 423, for a setting the settings file sets, unless the change is the file's own: TeamChange.Managed, ModelChange.Managed, OwnerChange.FromFile). The HTTP handlers of pkg/features/models
// and pkg/features/teamsettings are thin callers; anything else that changes the operations without a request (a file, a
// documented API) calls the same functions, so the rules exist once.
//
// Start here: team.go (ApplyTeam, the text of a team change), model.go (ApplyModel, ApplyFollow, the text of a model
// change), owner.go (ApplyOwner: take, release, set), clean.go (cleanTeam: a team's settings as saved, the Workflow link
// check, the email addresses), channel.go (the Teams and Slack channel IDs out of an ID or a pasted link, ValidChannel),
// mentions.go (a team's mentions checked and compared, the Teams team out of a channel link).
// catalog.go (ApplyCatalog: a catalog's rows, stale or merged) and tenant.go (ApplyTenant: a tenant's name, TenantChange.Check).
//
// Must not import: pkg/features, pkg/app, pkg/datasource, pkg/engine/sources.
//
// Invariants:
//   - A caller keeps what is about the request: who may do it, the revision check (operations.Stale), the reply. ApplyCatalog and ApplyTenant take the revisions and do the Stale check themselves: whether a catalog save is stale depends on the row merge. The
//     functions check what the change asks.
//   - An Apply function neither reads nor writes the state: it takes the document the caller holds under the operations'
//     lock (operations.Store.Change, ChangeModel) and returns the next one, so a refusal writes nothing.
//   - A change that changes nothing returns the document as it was, with no new lastChange and an empty text.
//   - The Grafana contact points are read by the caller before the lock (TeamEnv); a Workflow link is sealed here with
//     the key the caller gives, and the same link again is no change.
package changes
