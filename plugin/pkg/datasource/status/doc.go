// Package status is the datasource's view of the models as a whole: modelStatus (every visible model with its
// notification tags, alerts source, maintenance windows and how many entities have alerts, for the app's home
// page; with the query's source, only that source's models, and modelSources lists the sources with no read), the annotations (the notes on the entities, with the maintenance windows as bands) and the variable
// queries (modelList, entityList, signalList, dependencyList), and maintenanceWindows (the models windows from the
// app; maintenance.go), and nestedRoot (the root state of the models of one source that a name or an ID matches, for the
// evaluator of a custom entity that nests a model of another source: the source's list and snapshot only, no alerts or tenants; nestedroot.go).
//
// Start here: views.go (Views, Handlers), status.go (modelStatus, activeAlerts), status_sources.go (modelSources), frames_status.go (its frame),
// annotations.go (annotations and their frame), variables.go (the variables; defaultFirst).
//
// Must not import: the other views (graph, history, alerts) or the datasource package, the app's layers (pkg/app, platform, notify, channels, features), any source.
//
// Invariants: modelList and modelStatus show what the sources that work can list (core.ListModels); in modelStatus
// a source that can't list is a row with its error, and so is each definition a source couldn't load. modelList lists the main models by name (the references
// index, healthmodels/references: a model no other references; none claimed while a model isn't read yet), then the
// nested ones by name, each named "<name> · in <model>" (or "· in N models"), and puts the default model first, so a model variable
// starts on it. The model frames and modelStatus carry usedBy and main; modelList also has name, the model's own name (text is the label above, never to be matched: the settings file, the Settings API and the scripts read name). modelSources reads nothing; a modelStatus source key is the one modelSources gives (healthmodels.Sources.Key), an unknown one is an error. Both count the entities that define alerts (healthmodels.HasAlerts).
package status
