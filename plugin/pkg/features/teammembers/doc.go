// Package teammembers serves GET teams/{id}/members: who is in a Grafana team, for the Members box of the team's
// settings drawer (src/pages/Teams/TeamMembers.tsx). Each member's name and email come from Grafana's team members as the
// app's service account reads them (pkg/platform/access, the same read and cache as the teams list); for a team that
// syncs from an Entra ID group the reply adds the group, the last sync's time, its error and which team admins were kept
// without being in the group (pkg/features/groupsync stores them in hm_group_sync).
//
// Start here: resource.go (API, HandleGet), types.go (the wire shapes).
//
// Must not import: another feature (the sync's results come from pkg/engine/db), pkg/app, pkg/datasource.
//
// Invariants:
//   - The members' names and emails go to the team's members and org Admins only, as the team admins' logins do on
//     GET teams/{id}; everyone else gets the count (Hidden).
//   - A failed read never fails the reply: it answers 200 with what it has and the reason in Error (members) or
//     Sync.Error (the last sync), so the drawer shows the rest.
//   - A stored sync result counts only while the team still names the group it was made for.
//   - It reads and writes no state: any replica answers.
package teammembers
