// Package settingsfile is the settings file: YAML files that declare the teams' and the models' operations settings
// (what PUT teams/{id}, PUT model?id=, POST model/owner and PUT teams/{id}/follow change), by name, for people who keep
// their configuration as code (docs/contributing/design/settings-file.md). This package is the format and what it means: parsing
// and validating a folder of files, and resolving the declarations against the models and teams that exist to a Plan.
// Applying the plan is pkg/features/settingsfile.
//
// Start here: types.go (File and its parts; the JSON Schema plugin/schemas/settings-v1.json is generated from them by
// cmd/schema), parse.go (Parse: every error with file and line), dir.go (ReadDir: a folder, entries declared twice),
// resolve.go (Resolve: the teams, the declarations to a Plan), pick.go (which model a name means: narrowing, ambiguity, a name while a source is down), merge.go (the entries that apply to a model, a name beating a pattern), rows.go (subscriptions: entities by name, which declaration counts), plan.go (Plan, Note), mentions.go (a team's mentions: the tag by name among the chat's tags, the model scope by name or pattern).
//
// Must not import: anything outside the engine; the engine's notifier, sources or channels.
//
// Invariants:
//   - A file that doesn't parse or validate declares nothing; the other files still apply. A team, a model name or a
//     pattern declared twice is declared by none of the entries.
//   - A model is named, never by ID. A name must match exactly one model (tenant, subscription, resourceGroup and
//     source narrow it); a name no model has waits (a Note, Waiting), several models: applied to none, the Note says
//     which field to add.
//   - An entry with a name wins over a pattern (match) for the same model, field by field; two patterns: the first in
//     file order wins, with a Note when they differ. A team's subscription declared twice by name is applied from none.
//   - What can't be applied (a team Grafana lacks, an entity the model lacks, an environment variable that isn't set)
//     is a Note and leaves the rest of its entry applied.
//   - A secret is never in a file: the Workflow link is a reference ($NAME) to the environment.
//   - Resolve is pure and deterministic: the same files, models and teams give the same Plan.
//   - While a source did not list its models (Inputs.ModelsPartial) a name applies only with source: set: it may also fit a model of the source that is missing.
//   - A mention names its tag, never an ID: it must fit exactly one tag of the team's chat (Inputs.Tags; tagId tells two apart). An entry whose tag can't be told, or whose models are all unlisted, is Unresolved: it changes nothing and the team's stored mention under that name stays, so a scope is never dropped into "every card".
//   - Plan.Transient says something declared could not be read this round (a model's entities): the caller lifts no lock on what the plan lacks.
package settingsfile
