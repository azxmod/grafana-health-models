// Package install puts the app's objects into Grafana as its managed service account: the overview and entity
// dashboards, the library panels and the alert rules, in the folder "AzX Health Models" (ids.FolderUID).
//
// Start here: dashboards.go (Dashboards), librarypanels.go (LibraryPanels), loop.go (Loop: the install loop with its status, the datasources' intervals, EnrichedTeams), rules.go (Rules, the alert rules written and removed), rulesets.go (alertRules: what is written for the datasources and teams).
//
// Must not import: pkg/engine/notify, pkg/engine/notify/card, pkg/engine/channels/teams.
//
// Invariants:
//   - Dashboards go through /apis/dashboard.grafana.app/v2 (Grafana doesn't import v2 dashboards listed in
//     plugin.json); one is rewritten only when its embedded JSON's hash differs from its
//     azxmod.github.io/dashboard-hash annotation, so edits in Grafana survive until an update changes it.
//   - Library panels go through /api/library-elements (Grafana has no apis/… resource for them), stored as v1
//     panel JSON. Grafana rewrites a library panel's model when it's saved, so the hash is kept on the folder
//     (azxmod.github.io/library-panel-<uid>, merge-patched through /apis/folder.grafana.app/v1; a failed write is
//     an error, so the next try doesn't overwrite later edits). A panel moved out of the folder is moved back with
//     its own model. They don't hold up the alert rules: retried on the rules' ticks until they're in.
//   - The alert rules go through rules.alerting.grafana.app, locked (provenance "api"), rewritten when the
//     datasource's check interval, the Notifications switch (paused) or the app's version of them changes: one on
//     firedAlerts of one source (`source`, the key from the datasource's modelSources; KeepLast on errors and on no data,
//     which is what a custom model not evaluated yet answers; an alert resolves on the first evaluation that works and
//     no longer lists it, missingSeriesEvalsToResolve 1), so a source that fails keeps only its own alerts as they were: one
//     rule for each source of each datasource (Source; UID ids.AlertsRuleUIDOf, label ids.RuleLabel), the single rule of
//     an older version is deleted after them; one that
//     alerts only on the errors of the query over every source after a pending period (the datasource answers a read that keeps failing
//     with an error, a source still starting with no data); the errors rule and the alerts rules are made for every datasource of the type
//     (Datasource: the provisioned one's keeps the UIDs, another's has ids.AlertsRuleUIDOf, and with several its
//     firedAlerts asks for the models it owns, `owned`), and the rules of a datasource Grafana no longer lists are
//     deleted (a list that can't be read or is empty changes nothing); and one per team with a contact point (EnrichedTeam,
//     uid ids.EnrichedRuleUIDOf) on openCards for that team's enriched alerts, routed to its contact point; the rules of
//     teams that no longer have one are deleted.
package install
