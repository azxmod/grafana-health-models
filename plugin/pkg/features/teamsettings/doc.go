// Package teamsettings serves the teams' resources behind the Teams pages: GET teams (every Grafana team, set up or
// not, and the user's place in each), GET and PUT teams/{id} (a team's channel, Workflow link, contact point, email
// addresses and default model), PUT teams/{id}/follow (a team follows a model), POST teams/{id}/test (a test card or
// email), GET access/acknowledge (the datasource's question whether a user may acknowledge a model's alerts) and GET
// contact-points. It also forgets the teams Grafana no longer has.
//
// The handlers are thin: they decode, check who may do it, run operations.Stale and answer. What a change asks and how
// it changes the document (cleaning, the channel and link checks, the sealing of the Workflow link, the change text and
// lastChange) is pkg/platform/changes (ApplyTeam, ApplyFollow), the one place those rules live.
//
// Start here: api.go (API: its dependencies, the list, one team, the test card, the acknowledge question), view.go
// (the replies of GET teams and GET teams/{id}), save.go (PUT teams/{id}: the request, what a save is checked against
// and what it replaces, the contact points read before the lock), follow.go (PUT teams/{id}/follow), members.go
// (MemberEmails: the Grafana email addresses of a team's members for the email channel, cached for a minute; a failed
// read is logged and gives none), lookups.go (ValidChannel, ContactPointMissing, TeamEmails) and prune.go (Prune: a
// deleted team's settings go, its subscriptions go, a model it owned is released). The tag list of the mentions is
// pkg/features/mentions.
//
// Must not import: pkg/app, pkg/datasource, pkg/engine/sources. It imports pkg/features/models for the subscription rows
// (ownership.SameRow, operations.RowOf); models must not import it: a Teams channel override reaches models as the injected ValidChannel.
//
// Invariants:
//   - A save names what it changes (a setting, one model's subscription row) and the revision it read;
//     operations.Stale refuses it with 409 (reply.SendConflict, the team as it is now and who changed it) only when
//     the revision differs and the part it replaces is not what the page read.
//   - Only the team's admins and org Admins save a team's settings, follow a model for it or send its test card.
//   - A Workflow link is stored sealed with the state encryption key and never read back: a reply says only that
//     one is set. A link saved without the key, or with an invalid one, is refused.
//   - A changed or cleared target drops its last delivery result, which says nothing about the new one.
//   - Grafana listing no team at all is read as a failed read, not as every team gone.
//   - A follow save changes a Following subscription only; an Assigned subscription is the model owner's to change.
package teamsettings
