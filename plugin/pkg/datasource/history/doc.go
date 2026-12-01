// Package history is the datasource's view of what happened over the time range: a signal's history (values,
// states or both, downsampled), an entity's state history, an entity's timeline (its state and each signal's, with
// its children's and a nested model's rows), the signals' trends for sparklines, the model's timeline in
// tree order, and the daily status (per entity and day, the worst state and the time in each state).
//
// Start here: views.go (Views, Handlers), history.go (the handlers), histories.go (the signals' and the children's
// histories, read in parallel), frames_history.go (the frames, with the signals' thresholds, core.SignalThresholds), tree.go (treeOrder and
// treePaths: the model's entities in tree order, indented by depth), retention.go (the notice for a range that
// starts before the source keeps history). The chart per signal is signalchart; live.go tells a timeline signal row of a signal charted
// through a datasource of Grafana (meta.custom.live, or liveNote); the app recorder's reads are record.
//
// daily.go and dailytimes.go: dailyStatus, a frame per entity with a row per day (days start at
// midnight in the query's timezone, UTC when unknown; at most maxDailyRows entities; one sweep over the state changes, the days
// and the maintenance intervals, so the work grows with their number, not their product; maintenance seconds are shown for
// every model and left out of the states only where the objective leaves them out, core.ObjectiveGaps).
//
// Must not import: the other views (graph, alerts, status) or the datasource package, the app's layers (pkg/app, platform, notify, channels, features), any source.
//
// Invariants: the sources clamp, page and cache history (the Azure source's 12 h windows); this view only
// downsamples (states.BucketSize, states.Downsample) to the query's max data points. The signal's unit, thresholds
// and Explore link are extras: without the entity the history is still shown. A child whose history can't be read
// is named in a notice, not an error. A range that starts before the source's retention (healthmodels.Retainer)
// gets meta.custom historyFrom (RFC 3339) on its frames and an info notice on the first; the timeline panel draws the
// band.
//
// Every row of the timeline queries has the label entity (its ID) on its State field, for a native panel's data
// link (${__field.labels.entity}); meta.custom has the ID too, for the graph panel.
package history
