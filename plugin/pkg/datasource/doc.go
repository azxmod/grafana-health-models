// Package datasource is the AzX Health Models datasource's backend: it builds the model sources, routes each query
// type to the view that answers it, serves the resources (azure-alert, model-name, layout, acknowledge) and the connection
// test, over every model source (healthmodels.Sources).
//
// Start here: datasource.go (NewDatasource builds the sources and core.Env; newDatasource gathers the views'
// handlers; query parses, canonicalizes and dispatches; CheckHealth), resources.go (CallResource: azure-alert, layout (layout.go: the graph panel's layout, graphlayout.Answer),
// model-name, and acknowledge, which alerts.Views answers). The views are subpackages, each with the frames it
// builds: graph (graph, entities, entity, signals, dependencies, Resource Health), history (the histories and
// timelines, daily status), signalchart (the signal-query resource and the signalData query), record (the
// app recorder's reads), alerts (alerts, commitments, firedAlerts, openCards, acknowledge), status (modelStatus,
// annotations, the variables). What they share is core (the query model, core.Env, the sources' optional features,
// the frame helpers, Explore links, maintenance windows, the grace period); what they read from the app plugin is
// appdata. dstest has the tests' fake sources (Source, AzureLike), settings fixtures, query helper and Col (a frame's column by name).
//
// Must not import: the app's layers (pkg/app, platform, notify, channels, features) (another plugin process; appdata reads its resources over HTTP). Of the sources, only
// their constructors and, for custom models, the evaluations' contract (custom.Evaluations, EntityStatus,
// ErrNotReady and the reply types). The views don't import each other or this package; core and appdata import no
// view.
//
// Invariants: model IDs are opaque here (the sources own their form; names come from Model.Name or Sources.ModelName). A blank model, entity or signal
// returns no data. What a source doesn't have (core.ErrNotSupported) is left out of a view, not an error. Frames and
// meta.custom are source-neutral; the dashboards (plugin/dashboards/main.go), the graph panel and the app read their fields
// by name, so renaming one is a breaking change. Every query type has exactly one view. An Azure read error is a
// downstream error. acknowledge is a write (Azure's Alerts_ChangeState): approved tenants only.
package datasource
