// Package settingsfile applies the settings files (docs/contributing/design/settings-file.md): the teams' and models' operations
// settings declared as code in the folder of the app's settings_dir ini key, read at start and again when a file changes
// (about every 10 s, like the custom models folder). The format, the parser and what a declaration means are
// pkg/engine/settingsfile; this package reads the folder, the model list and Grafana's teams, and applies the plan.
//
// Start here: types.go (File, Deps), read.go (refresh: the folder, the model and team lists, the plan, read outside the mutex; judged; the environment
// references), apply.go (Apply: the plan as changes), run.go (Run, the loop of the instance that holds the state; Notes,
// what Diagnostics says).
//
// Must not import: another feature, pkg/app, pkg/datasource. What it reads and writes comes through Deps.
//
// Invariants:
//   - There is no second write path. Apply calls the same functions as the pages (pkg/platform/changes: ApplyTeam,
//     ApplyModel, ApplyOwner) under operations.Store.Change, as the actor "settings file" (lastChange, ownerChange, the
//     audit log). Only the instance that holds the state applies (the app's work loop); Notes can be asked of any.
//   - Which settings the files manage is stored with the team's and the model's document (Managed, ManagedRows), and the
//     apply functions refuse a page's or the API's change to one of them (423, reply.Managed). The file wins at each apply.
//   - Applying is idempotent: a setting that already is what the file says writes nothing, stamps no lastChange and gives
//     no new revision.
//   - Removing a declaration stops managing it: the setting stays as it is and is editable again. Nothing is released or
//     deleted because a line went away. That is done only when no file has an error and nothing declared went unread, and a
//     model only when its source listed completely (File.judged, the model list's check): a broken edit, a failed read, a
//     source that is down or answers empty never unlocks anything. While a round is not complete the lock lists only grow.
//   - Teams are created only for a `teams:` entry, only by the instance that holds the state, outside the operations' lock
//     (create.go): never for a team a model names, never renamed or deleted, a failed create is a note. A team list that
//     can't be read creates nothing.
//   - A part that can't be applied (a refusal of the rules, a team Grafana lacks, a missing environment variable) is
//     left out and noted; the rest of its entry is applied, and the part stays editable.
//   - A secret is an environment reference, $NAME: the plugin reads GF_PLUGIN_<NAME>, which Grafana passes when the
//     app's ini section declares the key `name` (e.g. name = $__env{NAME}). The Workflow link is sealed as the page seals it.
package settingsfile
