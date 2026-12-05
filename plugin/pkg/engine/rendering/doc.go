// Package rendering is what the app keeps about the cards' health graph images (docs/contributing/design/rendering.md): the Image
// rendering settings (jsonData rendering.enabled, rendering.imageTheme: dark, light or both), and the record of every
// image the app draws and uploads. The drawing itself is pkg/engine/notify/graphdraw, called from pkg/engine/notify/images.
//
// Every image is observable: RecordImage logs one Info line ("Image": model, entity, theme, outcome, drawing
// time, bytes), counts it in the Prometheus metrics azxmod_render_* on the default registry (metrics.go; the SDK serves
// it, Grafana exposes it at /metrics/plugins/<id>; only the app imports this package), and keeps it in a ring of the
// last 100 (stats.go: Stats, HandleStats, the app's GET rendering/stats for the Rendering tab of the Diagnostics page).
//
// Start here: rendering.go (the setting, the themes), drawn.go (RecordImage), stats.go (the ring and its summary),
// metrics.go.
//
// Must not import: pkg/app, pkg/features, pkg/platform.
//
// Invariants:
//   - An outcome is ok, error (the drawing or the upload failed) or canceled (the caller's time ran out); a canceled
//     image is no failure on the Diagnostics page.
//   - The ring and the metrics are per process: a settings save makes a new app instance, which keeps counting in the
//     same process.
package rendering
