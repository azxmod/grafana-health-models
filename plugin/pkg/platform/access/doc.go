// Package access answers who may do what in the app: Grafana's org roles, its teams, their members and their team
// admins (the team permission Admin), read as the app's managed service account (teams:read,
// teams.permissions:read and org.users:read in plugin.json's iam) and kept for 30 s.
//
// Start here: access.go (Access: RolesOf, MayEditTeam, MayMute, InAnyTeam, MayEditModel, MayTake), roles.go
// (CanChange, NotifyAccount, DatasourceAccount: the checks by Grafana role and login), teams.go (TeamIDs, TeamGone: whether Grafana has a team; an unreadable or empty list says nothing). The rules
// by role are the table "Who may change what" in docs/contributing/design/model-ownership.md; the callers (the resources in
// pkg/app, Mute, Resolve and the maintenance windows) pass the owner and Assigned teams they got from
// pkg/engine/ownership, so this package knows nothing of models.
//
// Must not import: pkg/engine/notify, pkg/engine/ownership.
//
// Invariants: a check that found no team, or no place in it, reads Grafana again when what it read is older than
// 200 ms, so a team or member added a moment ago counts at once. Without the service account every check about a
// team fails with ErrNoGrafana, never allows. The frontend only hides what a user may not do; these checks decide.
package access
