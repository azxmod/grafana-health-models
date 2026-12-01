// Package settings reads the app plugin's settings (jsonData and secureJsonData) into typed values: the connections
// (the Teams bot, the images storage, the email server, the state encryption key, Grafana's address), the plugin's own
// database, the retentions and the flapping threshold.
//
// Start here: settings.go (Connections, Parse, Unset), database.go (Database: the db.Config), retention.go
// (HistoryRetention, RecordsRetention, TimelineRetention and the lines that log them), flap.go (FlapChanges).
//
// Must not import: pkg/app, pkg/platform/dbsetup, pkg/datasource, pkg/engine/sources. It only reads settings; it opens nothing.
//
// Invariants:
//   - Reading never fails the app: a setting that is wrong is reported in the value's error field (or the returned
//     error) and the value falls back to its default, so the app runs and the Configuration page says what to fix.
//   - A value of "-" counts as not set (Unset): a deployment that can't leave a secret empty passes it.
package settings
