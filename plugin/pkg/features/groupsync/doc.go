// Package groupsync makes the members of a Grafana team the users of an Entra ID group (docs/administration/entra-groups.md,
// issue "Create Grafana teams and sync their members from Entra ID groups"). A team names its group in the settings file
// or the settings API (`group:`, the team's Group); Grafana OSS has no team sync of its own.
//
// Start here: types.go (Deps, Result), sync.go (Run, Round: one team's sync), notes.go (what Diagnostics says).
//
// Must not import: another feature, pkg/app, pkg/datasource. What it reads and writes comes through Deps: Microsoft
// Graph (pkg/engine/directory) and Grafana's users and team members (pkg/platform/grafana).
//
// Invariants:
//   - Only the instance that holds the state runs it (the app's work loop); Notes can be asked of any.
//   - A team is synced only while its group is declared by the settings file or the settings API
//     (operations.Team.SyncsGroup). Removing the declaration, or the team's entry, ends the sync: nothing is removed
//     from the team and the team is never deleted or renamed.
//   - A round is due at start, every 5 minutes, and within about 10 seconds of a change to which teams name which
//     group or to the directory setting (fingerprint). A round with a failed team is made again after a minute. The directory's users are read once per group per round.
//   - Group members are the users of the group and of its nested groups (transitiveMembers). A Grafana user matches by
//     email (case ignored), else by login = the user principal name. A group user without a Grafana user is counted
//     "not signed in yet" and added by a later round, once they have signed in.
//   - The team's members become the matched users: missing ones are added, the others removed. A team admin who isn't
//     in the group is kept while the directory tenant still has the user (Deps.Exists: mail, else sign-in name,
//     User.Read.All); one it lost is removed, and a failed lookup keeps the admin and says so (Result.Warn). A failed read (Graph, Grafana's users or members) changes nothing for that team; a failed change
//     stops that team's round with what was done kept. The result of each team's last round is on Diagnostics and, with the logins of the kept admins, stored in hm_group_sync (Deps.Save, pkg/engine/db) for the team's Members box (pkg/features/teammembers); a team that stops syncing loses its row (Deps.Keep). A failed store is logged and changes nothing else.
//   - Each change is one audit log line, by the actor of the declaration: "settings file" or "settings API".
package groupsync
