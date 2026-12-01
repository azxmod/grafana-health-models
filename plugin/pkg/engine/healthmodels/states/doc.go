// Package states is what health states do, whatever the source: how signals and children roll up into an entity's
// state, how long a state lasted (health objectives), how a signal's points are downsampled or combined, and the
// alerts that health states raise.
//
// Start here: rollup.go (SignalState: a value against the degraded and unhealthy rules; EntityState: signals plus
// children by impact and the dependencies rule), objective.go (StateDurations, which takes the intervals a health objective leaves out, such as maintenance windows; LeftOut; StateTimes.Achieved), downsample.go
// (BucketSize, Downsample, WorstOf, BestOf), statealerts.go (StateAlerts: the alerts raised from health states, for
// custom models and Azure models set to Grafana alerts).
//
// Must not import: any source (pkg/engine/sources/...), pkg/datasource, the rest of the engine (state, notify, channels), pkg/platform, pkg/features, pkg/app.
//
// Invariants: everything here is pure (no I/O, no clock). The roll-up follows Azure Monitor health models: Unknown
// ranks lowest in worst-of; a Limited child counts one state better, a Suppressed one not at all; MinHealthy and
// MaxNotHealthy count children against the thresholds, in Absolute or Percentage. A state alert's ID is unique per
// state change, so a change from Degraded to Unhealthy is a new alert.
package states
