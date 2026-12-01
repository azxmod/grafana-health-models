// Package appdata is what the datasource reads from the AzX Health Models app plugin, through Grafana's API as the
// datasource's managed service account (plugin.json "iam": plugins.app:access): nested plugins don't get the app's
// settings, and alert rules run without a browser.
//
// Start here: appsettings.go (SettingsReader: the app's jsonData and its operations, AppSettings and what they
// decide, in modelsettings.go: AlertsSourceOf, OnlyCommitmentsFor, NotificationsOnFor, TypeSet; Endpoint.GrafanaAccess,
// AppID; Endpoint: the datasource's Grafana address, its grafanaUrl setting, per instance and carried by the readers), maintenancereader.go
// (MaintenanceReader: the app's maintenance windows), customeval.go (CustomEvaluations: the custom models' evaluated
// states, history and notes, the custom source's custom.Evaluations and custom.AnnotationReader),
// recorded.go (RecordedHistory: an entity's history as the app recorded it, for sources that keep their own), snapshots.go (Snapshots: what the app's poll stored of a source's models, for the datasource that poll reads through), settled.go (Settled: the settled reads of a source, read and written through the app, so a source asks for the time that has settled once), get.go (getJSON: the one GET every reader here makes: path, query, a limit on the answer, an error prefix, a hook for a status that means something; Resource, the path of an app resource), teamaccess.go (MayAcknowledge: the app says whether a user's team owns
// a model).
//
// Must not import: the app's layers (pkg/app, platform, notify, channels, features) (another plugin process), the datasource's views or core.
//
// Invariants: every read is a GET of the app's resources or settings, never a write (the one PUT is settled's: the datasource stores what a source returned). The settings are cached a
// minute; the windows 10 s, a failed read of them 30 s (so queries don't each wait for an app that is down).
package appdata
