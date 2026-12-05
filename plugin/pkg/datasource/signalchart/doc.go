// Package signalchart is what the entity view's chart per signal needs: the signal-query resource, which says where a
// signal's own data comes from (its datasource, query, unit and thresholds), and the signalData query for a source
// that reads the data itself (docs/contributing/design/signal-charts.md).
//
// Start here: signalchart.go (Views, Handlers, SignalQuery, signalData, noteFrame).
//
// Must not import: the other views, the datasource package, the app's layers (pkg/app, platform, notify, channels, features), any source.
//
// Invariants: a signal that can't be charted (a source without DataQuery or SignalData, or several series) answers
// with a note saying why, not an error. The thresholds are core.SignalThresholds, the same as the history frames'.
package signalchart
