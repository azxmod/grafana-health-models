// Package devseed writes past data for development and demos, in seconds: the fast mode of tools/seed
// (scripts/README.md). The program plans what happened over the last days (alerts with their events, health changes,
// maintenance windows, closed cards) and posts it to POST seed/fast; this package writes it through the stores the running
// plugin uses (the timeline's recorder, the history tables, the records), so the pages show a week of activity without a
// real incident, and takes it back (DELETE seed/fast).
//
// Start here: types.go (Plan: what the program posts; Manifest: what a run wrote), store.go (Seeder: Apply, Clear),
// resource.go (HandleFast: the guard and the two methods).
//
// Must not import: another feature, pkg/app.
//
// Invariants:
//   - The resource exists only where the app's ini has dev_seed = true (IniKey; the caller registers it then). Only
//     stack/grafana/grafana.ini declares it, so the local stack and the worktrees have it and no deployment does. Org Admins only.
//   - The seed touches only what it wrote. Cards: the server makes their keys in a group of its own (cardKey: the model, the
//     entity, then "seed", the run and the card's name), never one the notifier uses, refuses a key already in the records and
//     forgets only the keys it made. Incidents: an alert the database already numbered, or would join (it opened within the
//     incident gap of one's start or end), is left out; the events carry "seed":"<run>" in their detail and Clear deletes only
//     those, and the incident only when no event is left. History: an entity or signal that already has rows in the span the plan
//     gives it is left out whole, and a row is in the manifest only when its insert stored it. What was left out is in
//     Result.Skipped.
//   - A run has a tag. The manifest of what it wrote (the exact keys; a snapshot of kind devseed named by the tag, the list of
//     tags the snapshot with no model) is saved before the incidents, cards and windows (whose keys are the run's own) and again
//     at the end with the history rows that were stored, so a run that stops during the history leaves those rows (they are
//     past dates; Clear of the tag, or a run again, doesn't know them). Applying a tag again clears its manifest first: the same
//     run twice leaves one run's rows. Clear with no tag takes back every run.
//   - Rows are written through the plugin's own packages (the alertevents recorder, db, records), never by SQL here; the
//     deletes are the db package's by-key ones.
//   - Nothing is posted to a channel and no event carries a link: the Posted rows are the plan's, not a delivery's.
package devseed
