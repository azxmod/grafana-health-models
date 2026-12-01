// Package maintenance is the maintenance windows (docs/notifications/maintenance.md): which notifications a window holds
// back, the watcher's step that applies the windows' starts and ends, the annotation region on the timelines, and the
// maintenance resource behind the app's Maintenance page.
//
// Start here: maintenance.go (Windows, New, Hold: the notifier's notify.WindowScope; Round: the watcher's step; roll: a
// repeating window moves on to its next occurrence),
// scope.go (which entities a window covers, and an alert above a window that fails only because of covered ones;
// the model's graph, memoized), window.go (a new window from the request: the name, the targets and the times or the repeat rule validated, the models' names and
// the entities' titles looked up), forget.go (ForgetModel: what the records keep of a gone model), resource.go (Routes mounts the resources; HandleMaintenance and HandleMaintenanceWindow read the request: GET and POST /maintenance,
// POST /maintenance/{id}/end, PUT (an edit) and DELETE /maintenance/{id}), operations.go (Create, Edit, End, Delete: the four operations as functions the handlers call, each answering a view or a refusal), allowed.go (who may schedule or change a window), annotations.go (the Grafana annotation region).
//
// The window records and the held notifications are the core's (records.Records, records.Window): this package changes
// them only through the records' methods, and holding back and releasing are the core's (holdOf asks Hold,
// ReleaseHeld posts what nothing holds any more).
//
// A repeating window (hmmaint.Repeat) is one record: its Start and End are the current occurrence, and Round moves
// them on when it has ended (Records.RollWindow), keeping the occurrence that ran as a past window of its own (Series
// names the repeating one). The occurrences are worked out from the rule, never stored, so a stop loses nothing.
//
// Must not import: features/mute, pkg/engine/channels/teams or any other channel's package.
//
// Invariants:
//   - A window has targets (a model each: the Model or chosen entities, each with what is below it) and a name, not one
//     notification group: whether a notification is covered is decided when it comes (Hold), never stored per group.
//     A window stored without targets (the single-scope format) is dropped when the records are read.
//   - Editors and Admins schedule, edit, end and delete; anyone else needs the right for every target (Options.May: the
//     model's owner and Assigned teams). An edit needs it for the targets it changes, and for all old and new ones when the
//     name, reason or times change too (allowedEdit).
//   - Hold may read the model's graph (graphOf, a 15 s memo): the core calls it before its lock, never under it. A graph
//     that can't be read covers nothing below the window's entity: the notification is posted.
//   - A window's Phase is written after its work (Round): a start or end that passed while the plugin was stopped,
//     or whose work a stop interrupted, is applied on the next round, the same work done twice. A deleted window is
//     kept until it's applied, then forgotten.
//   - A running window can be edited (its start stays): the edit records the models of the old and the new targets in
//     Window.Pending with the save, and the watcher step redraws their cards, releases what removed targets held and
//     clears it, so a stop in between is recovered by the next round.
//   - An edit (PUT) names the revision it read (required) and is saved before its annotation is moved: the band is best
//     effort, so a stop between the record and the annotation can leave it stale until the next edit.
//   - A window carries a revision, raised by each change a person makes (schedule, edit, end, delete) with who and
//     when (records.Window.Rev, LastBy). An edit names the revision it read: another is refused (409) with the current
//     window, and only a window that has not ended can be edited (Records.EditWindow decides under the records' lock).
//   - Whether a repeating window's occurrence ran is stored: Began is set when its start is applied (PhaseActive). An
//     occurrence that never began (the plugin was stopped through it) leaves no past record, and its band is kept in
//     Unband until bands removes it; the next occurrence's band is written by bands too (every round, from the stored
//     windows), so a stop between Records.RollWindow and the annotation work loses nothing. An edit of a repeating window
//     whose occurrence has ended and not yet rolled on rolls it first (Round), so the save goes through.
//   - A repeating window's occurrence is held and applied like a window's (Hold and Round see Start and End). Round rolls it
//     on only after its end was applied (PhaseDone), and records the occurrence as past only when the plugin saw it begin;
//     a past occurrence (Series set) is never rolled. End now ends the occurrence, Edit and Delete act on the series; an
//     edit of a running one keeps its start and end and changes the rule from the next occurrence; a running window
//     can't change between once and repeating. An occurrence must be shorter than the gap before the next (Repeat.Validate).
//   - The annotation is best effort: the window works without it, and a failed save leaves none behind.
package maintenance
