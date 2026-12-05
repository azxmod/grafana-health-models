// Package incidents turns the alerts of a range into one row per incident, for every count and list of alerts of a time range: the History view, the alert count, the commitments frame, and
// the graph's bells (Rows is the one entry point). A row carries Ending, how the incident ended, which the History view
// shows as the status badge.
// An incident is what the alert's timeline shows: where the app has the alert's events (Read, resource GET
// timeline/incidents) the row takes the incident's start, end and worst severity from them (ByKnown), so a row and its
// timeline agree; alerts the plugin never posted (notifications off, before it ran) are merged by the gap between them
// (Merge: one entity's alerts that overlap or follow each other within a couple of minutes).
//
// Every row has a number: the app's events and its numbered incidents without events (Known.NumberOnly, put on the rows by
// Fill) give it, and NumberRows asks the app once (resource POST timeline/numbers) for the rows still without, keyed by
// the entity label (Alert.EntityName, else Entity) and the start in whole seconds, as the notifier keys the incident when the
// alert rule reports it; Assign gives the Firing list's alerts the number of the row they fall in. Only the alerts lists
// number (the Alerts page's, the dashboards' alerts tables; Firing and History): the counts and the graph's bells don't. An app that doesn't answer leaves the rows without numbers.
//
// Must not import: the views (pkg/datasource/alerts, graph), another datasource package but core and appdata.
//
// Invariants: a row is open while a member alert still fires, whatever event ended the incident; its severity is the
// worst of the incident and its id, name and description are those of the alert of that severity.
package incidents
