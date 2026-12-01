# Custom health models

Design notes for maintainers. For users: [Custom health models](../../health-models/custom/overview.md).

Design for custom health models, native to Grafana: defined and evaluated in Grafana, with signals on any datasource Grafana
has, for anyone, with or without Azure. Azure health models become one model source among others. A model of Azure
resources can be native too: its signals are KQL, metrics and Resource Graph queries through Grafana's Azure Monitor
datasource, with no Azure health model behind it.

## Two kinds of model

Each model is one or the other, and one Grafana shows both. The model ID picks the source: an Azure resource ID,
or `custom/<name>`. The views and cards are the same for both.

| | Azure health models | Custom models |
| --- | --- | --- |
| Maintained in | Azure: the portal, Bicep or Terraform | Grafana: YAML files in a folder, or the custom models API (Terraform, scripts); later an editor |
| Read through | The Health Models REST API | The app's own definitions |
| Evaluated by | Azure | The app's evaluator |
| History | Azure's (30 days), copied into the plugin's database | The plugin's database |
| Signals | What Azure supports | Any Grafana datasource, Azure Monitor included |
| Alerts | Azure's alerts, delivered by Grafana | Grafana alerting on the state changes |
| Azure-only extras | Acknowledge, Resource Health, portal links | Only what the source offers |

Decided:
- definitions as YAML in git first; an editor in the app later, on the same format;
- one graph mixing custom entities and Azure models later, with the source layer designed for it now;
- the plugin IDs stay; its name and docs stop assuming Azure.

## Models made through the API

[Custom models API](../../reference/custom-models-api.md), `pkg/features/custommodels`. A model is a document of the state's kind
`custommodel` (table `hm_custom_models`, key the model's name): the model file's structure as canonical JSON, a revision, the
last change. One parser: the body is indented and read by `format.Parse` as a file named `api/<name>`, so its errors have the
file's shape.

- **Where the sources read them.** `custom.Source` takes the folder's files and a `StoredModels` reader (`SetStored`), read
  with the folder at each rescan (10 s) and merged by name; the folder wins a name, and the stored model is an invalid
  definition while a file defines it. The app's reader is the operations store (the state refreshes a replica's copy); the
  datasource has no database and no service account that may read the state, so it reads the app's resource
  `GET custom/definitions` as it reads the evaluations (`appdata.CustomDefinitions`), with the request's Grafana access.
  A failed read keeps the last one. The alternative, the datasource opening the database itself, would need the
  database settings in a second plugin and a second state reader.
- **The ID is `custom/<name>`** from either store, so everything keyed by it (settings, owners, cards, nesting by name,
  the settings file's names) follows a model that moves.
- **Evaluation.** The app evaluates API models like files: the evaluator's source is the same `custom.Source`. The source
  exists without a folder (`custom_models_dir` unset), so an install with only API models works.
- **Errors.** Cross-model problems (a ring of nested models, a name clash with the folder) and everything the parser finds
  after a datasource went away are the source's invalid definitions, named `api/<name>`: they reach Diagnostics, the
  Health models page and Save & test as a file's do.

The work is tracked on the [project board](https://github.com/orgs/azxmod/projects/2), label `custom-models`.

## What stays as it is

Everything people see works on entities, relationships, signals, states and history, not on where they come from:
- the graph panel (graph and timeline views) and the entity drawer;
- the dashboards;
- commitments, health objectives and Achieved;
- the alert rule's labels, the Teams card, groups and owners.

The roll-up rules (worst-of, best-of, impact) and the objective calculation are already in Go
(`pkg/engine/healthmodels`). Every maintenance window leaves its time out of the objective of the commitments it covers
(`healthmodels.ObjectiveExcluder`, which only the custom source has): Azure computes its own objectives, and the plugin
doesn't change them.

## Model sources

The datasource's views (`pkg/datasource`) read models only through `healthmodels.Source` (`pkg/engine/healthmodels/source.go`).
Azure health models implement it in `pkg/engine/sources/azure`, custom models in `pkg/engine/sources/custom`.

| Group | Methods |
| --- | --- |
| Required | `Owns`, `Models`, `ModelName`, `Entities`, `Entity`, `Relationships`, `EntityHistory`, `SignalHistory` |
| Optional | `Alerts`, `FiredAlerts`, `Acknowledge`, `ResourceHealthEvents`, `ResourceTenants`, `WithDefinitions`, `EntityResource`, `NestedModel`, `InvalidDefinitions` |

The datasource holds every source in a `healthmodels.Sources` (`pkg/engine/healthmodels/sources.go`), itself a `Source`:
each read about one model goes to the first source whose `Owns` says the ID is in its form. `Owns` looks at the
form only; the source's reads validate the ID. It covers both model IDs and alert IDs, so a source's ID forms must
not overlap another source's. No source owning the ID is `ErrNoSource`, a bad request: "no source for health
model …" (`For`), or "no source for alert …" (`ForAlert`, acknowledging).

`Models` lists every source's models in order; a source that fails gives a `SourceError` (named by the source's
`SourceName`) joined into the error, and the others' models are still returned. `modelList` and `modelStatus` use
what was read: the failure is logged with the source's name, and `modelStatus` adds a row named after the source
with its error (no ID), which the Configuration page shows like a model it can't read. Only when every source
fails do they return the error. The alert rule's `firedAlerts` and acknowledging fail on any source's error, so the
rule alerts rather than going quiet and nothing is acknowledged against a partial list. A source with definitions
it couldn't load (`DefinitionChecker`, custom: model files that don't validate) adds a row per definition to
`modelStatus`, named after the file, with every error on its own line.

A handler calls an optional one through `pkg/datasource/core/source.go`, on the source that owns the model ID (the alert ID
for acknowledging, the model's ID for Resource Health and tenants); `FiredAlerts` and the connection test ask every
source that has them (one failing fails the call; the connection test sums their counts). It returns a "not
supported" error for a source without the feature. A source without one gets no such feature in the UI: no
Acknowledge button, no Resource Health tab, no portal links. A source without alerts gets no alert badges and no
"alerts could not be read" notice, and its `alerts` table is empty; the home page shows "—" for its active alerts.

**Type.** Each source labels its models with its own words (`healthmodels.Typer`: "Azure Monitor", "Custom" for custom
ones); `Sources.Models` sets `Model.Type`. `modelStatus` has it as the `Type` column (the home page's Type column after
the name), `modelList` as a `description` field, which the model pickers show as the option's description.

**Names.** A model's name is its source's: `Model.Name` in the list, and `ModelName(id)` (required, reads nothing)
for an ID that isn't listed, such as a nested entity the identity can't read. A nested entity's ID comes from the
nesting entity's source (`NestedModel`, on the source that owns the parent model), its name from the source that
owns the nested ID (`Sources.ModelName`), so a custom entity nests an Azure model too. The `graph` frame carries
both (`nestedModel`, `nestedModelName`), and the app finds a nested entity's root by that name (the root entity has
the model's name), or, when the source names none or no entity has the name, as the entity without a parent that
has the most entities below it. The Configuration page names a saved default model it can't list through the
datasource's `model-name?id=` resource (`Sources.ModelName`), and shows the ID only when no source owns it.

**One model, no conversion yet.** The types are Azure's schema, so Azure's responses decode straight into them, and
custom models share them. Nothing outside `pkg/engine/sources/azure` sees Azure's API. When Azure's schema changes in a
new API version, or custom models need something it can't express, `azurehm` gets its own wire types and converts;
the rest stays.

**Model IDs say their source.** An Azure model's ID is its resource ID (`/subscriptions/…/healthmodels/<name>`). A
custom one is `custom/<name>`. Azure owns every ID starting with `/` (a malformed ARM path still gets Azure's
"invalid health model resource ID"), the custom source every ID starting with `custom/`; any other ID gets "no
source for health model". The datasource picks the source from the ID, so `modelList` lists both, and a custom entity
points at an Azure model the way nested entities do.

## Definition

A custom model is a YAML file in the Azure health model's schema. Each signal names a Grafana datasource and a query
in place of an Azure workspace or resource.

```yaml
apiVersion: healthmodels.azxmod.github.io/v1
kind: HealthModel
name: shop
tags: { team: "shop" }  # the model's tags
entities:
  - name: shop                      # the root: the entity with the model's name
    displayName: Shop
  - name: checkout
    displayName: Checkout
    icon: UserFlow
    healthObjective: 99.5
    dependencies: { aggregationType: MinHealthy, unit: Absolute, degradedThreshold: 2, unhealthyThreshold: 1 }
  - name: orders-api
    displayName: Orders API
    icon: SystemComponent
    impact: Standard                # Standard | Limited | Suppressed
    dependencies: { aggregationType: WorstOf }
    signals:
      - name: error-rate
        displayName: Error rate
        datasource: { type: prometheus, uid: prom }
        query: { expr: 'sum(rate(http_requests_total{job="orders",code=~"5.."}[5m])) / sum(rate(http_requests_total{job="orders"}[5m])) * 100' }
        dataUnit: Percent
        refreshInterval: PT1M
        reducer: last
        evaluationRules:
          degradedRule: { operator: GreaterThan, threshold: 1 }
          unhealthyRule: { operator: GreaterThan, threshold: 5 }
relationships:
  - { parent: shop, child: checkout }
  - { parent: checkout, child: orders-api }
```

The fields, with their types and allowed values, are in the generated
[field reference](../../reference/custom-model-fields.md) (`pkg/engine/sources/custom/format`; every other field is
an error).

- **Root:** the root entity has the model's name, as in Azure. Entities without signals are fine (they roll up their
  children).
- **Queries:** a signal's `query` is that datasource's own query model, as in a panel's target (YAML, kept as JSON).
  The evaluator sends it unchanged and reduces the result to one value with the signal's `reducer` over the first
  series (`last` by default). The datasource isn't checked on load; the evaluator reports one it can't query.
- **Shared types:** a file becomes `healthmodels` types like Azure's responses: entities with every state `Unknown`
  (until the evaluator), signals in the `datasources` signal group (`signalKind` `DatasourceQuery`, with
  `datasource`, `query` and `reducer` on the signal; the signals table names the kind "Datasource query", and the
  signal's info shows the datasource and the query as JSON), the roll-up as `DependenciesRule`, relationships named
  `<parent>:<child>` (a name can't hold `:`, so they're unique).
- **Validation:** a file is one YAML document (a second one, after `---`, is an error); numbers must be finite. It
  is parsed and checked as a whole; every problem is reported with the file, the line and the
  path, e.g. `shop.yaml:30: entities[2].signals[0].evaluationRules.degradedRule.operator: "Above" isn't one of
  GreaterThan, …`. A file with any error isn't loaded (its model isn't listed). Its errors are a `modelStatus` row
  named after the file (the Configuration page and the home page show them, one per line) and a warning in Grafana's
  log, once per change.
- **Files:** one model per file, `*.yaml` or `*.yml`, in a directory and its subdirectories (hidden ones skipped),
  provisioned as dashboards are. Links are followed for the directory and for files, so a Kubernetes ConfigMap
  mount (each file a link into a hidden, swapped directory) reloads on an update; linked subdirectories aren't
  walked, and a link to nothing is an invalid file. The datasource reads the directory from its ini section, `[plugin.azxmod-healthmodels-
  datasource] custom_models_dir` (`GF_PLUGIN_CUSTOM_MODELS_DIR`); unset, there's no custom source. The app reads the
  same directory from `[plugin.azxmod-healthmodels-app] custom_models_dir` for the evaluator; unset there, custom
  models stay Unknown (and their reads fail, the evaluator being unreachable). Locally that's
  `stack/models/custom/` in the repo, mounted at `/etc/grafana/custom-models`. In Azure ([examples](../../../examples/azure-container-apps/README.md))
  the image has the same path with the sample model `testdata-demo.yaml` baked in (on the TestData datasource, which the
  image provisions); your own models go in by rebuilding the image, or by mounting a directory (e.g. an Azure Files share) at that path. The files are read when the datasource
  starts and looked at again on a read at least 10 s after the last look (the alert rule reads every minute); when
  any file was added, changed or removed, all are read again. Two files with the same model name: the first by path
  wins, the other is an error.
- **Failing signals:** `modelStatus` counts each model's signals with an error (`Failing signals`); the home page
  shows "N signals failing" next to the state, so a broken query isn't hidden behind a Healthy entity.
- **Without Azure:** when the datasource's Azure settings don't work (no credentials), `azurehm.Unavailable` stands
  in for the Azure source: every Azure read and feature (alerts, the alert rule's `firedAlerts`, acknowledging,
  Resource Health) answers with that error, and custom models still work.
- **Save & test** reports the connection test (Azure) and, for the custom source, how many models it loaded and
  how many files are invalid, or why it can't list them (a missing directory). It fails when the connection test
  fails, or when there's none and no source can list its models.
- **Import and export** (planned): import from Azure would turn a model's signals into
  Azure Monitor datasource queries, the Explore links' mapping (`pkg/datasource/core/explore.go`) reversed, and keep entities,
  relationships and rules. Export to Azure would go the other way for signals that map.

## Editing in VS Code

`plugin/schemas/healthmodel-v1.json` is a JSON Schema (draft 2020-12) of the file format. With the Red Hat
YAML extension (`redhat.vscode-yaml`, recommended in `.vscode/extensions.json`) a model file gets completion,
hover descriptions, the allowed values of the enums and errors as you type. Two ways to attach it:

- the repo's `.vscode/settings.json` maps `stack/models/custom/*.yaml` to it;
- a modeline on the file's first line, for files anywhere else:
  `# yaml-language-server: $schema=<path or URL>/healthmodel-v1.json` (the example files have it, relative).

The schema is generated, never edited: `go run ./pkg/engine/sources/custom/cmd/schema` in `plugin/` (mage runs it before
the backend builds, and `./scripts/dev/check.sh` fails when the committed file differs). The same command writes the
[field reference](../../reference/custom-model-fields.md) from the same schema and descriptions, one table per object
(`reference.go`; the sections are listed in `descriptions.go`, and a test checks every object has one). The structure comes from the
parser's types (`format.File` and its parts, by their `yaml` names), the enums (operators, units, refresh intervals, with their descriptions) from the Go lists in `vocabulary.go`, the other enums from their Go lists,
and the field descriptions from the generator's `descriptions.go`. A Go test checks that the examples and the
whole-model YAML examples in `docs/health-models/custom/` validate, that broken files are rejected by both the schema and the parser, and that every term of the vocabulary has a description and every suggested refresh interval is one the parser takes.

The schema checks the structure: no unknown fields, required fields, the enums, `healthObjective` above 0 and at
most 100, the thresholds' range and which of them each `aggregationType` needs, names and durations by pattern, a
signal needing a datasource, a query and a rule. Only the parser checks what a schema can't say: that the
relationships' entities exist, the root entity is named like the model, names are unique, the relationships have no
duplicates or cycles and every entity is under the root, that `unhealthyThreshold` is on the right side of
`degradedThreshold`, and a `refreshInterval` of at least 10 seconds. The schema accepts what the parser does: an empty value (`relationships:`) is "not set" for every optional field,
and a bare number or boolean in a text field (`team: 7`, `displayName: 2024`) is read as text. Enums stay
strict. Patterns only apply to strings, so a bare number passes a name's pattern where the parser may reject it
(`1.5` has a dot): parser-only.

## Example model

`stack/models/custom/online-shop.yaml` is the Azure test model's "Online shop" (`stack/models/azure/`) as a custom model on
Prometheus, with the same shape: the commitments Checkout (health objective 99.5, a parent of
Product search), Product search and Sales reporting (`Limited`), Storage shared by three parents, Cache
`Suppressed`, and Payments (an entity that nests a model in Azure, a plain entity with its gateway and fraud check here). Next to it,
`stack/models/custom/testdata-demo.yaml` is a two-entity model on Grafana's TestData datasource (provisioned as uid
`testdata`), which needs nothing else running, and `testdata-cycle.yaml`, one commitment that goes Healthy, Degraded and Unhealthy for
20 minutes each by the clock (TestData's `predictable_csv_wave`), so its alerts fire and resolve every hour and the Alerts
history has regular rows without an owner or a running scenario. A Go test loads all of them, so they stay valid.

Its data is local, in the root `docker-compose.yml`:
- `custom-demo` (`stack/models/demo/generator.py`) simulates the shop: every service (the three flows, `web`,
  `orders-api`, `catalog-api`, `queue`, `storage`, `cache`, `payment-gateway`, `fraud-check`) serves requests every
  second, as `shop_requests_total{service, code}` and the histogram `shop_request_duration_seconds{service}`, plus
  `shop_queue_messages{queue="orders"}` and `shop_cache_hit_ratio{service="cache"}`;
- `prometheus` scrapes it every 15 s; Grafana has it as "Custom demo Prometheus" (uid `custom-demo-prometheus`).

The signals are error rates (Degraded above 1 %, Unhealthy above 5 %), p95 latencies (`histogram_quantile` over 1
minute; 2.5 and 10 times the service's healthy p95), the queue's backlog and the cache's hit rate (`LessThan`).
`./scripts/test/custom-demo.sh set <service> degraded|unhealthy [--minutes N]` sets a service's error rate and latency
inside that state's band (or `errors=`, `latency=`, `rate=` manually), like `stack/models/azure/signals.sh report` for the
Azure model. A query sees the change within ~30 s, and the way back to healthy after about a minute (the queries'
1-minute window).

## Evaluator

It runs in the app's backend (`pkg/engine/sources/custom/evaluator`, started by `pkg/app`), which reads the same
model files as the datasource: `custom_models_dir` is set in both ini sections.
- every signal's query runs on its `refreshInterval`, or on the app's `customDefaultInterval` (jsonData, a Go duration
  from 10 s to 1 h, default 1 m; the Custom models tab) when it has none: the parser leaves the interval empty, so the
  default is not part of a signal's definition and changing it resets nothing. A saved change makes a new app instance
  and so a new evaluator, which continues from the stored states (a check every 5 s, 8 queries at once), through Grafana's query
  API (`/api/ds/query`) as the app's service account (`datasources:query`). The query is the signal's `query` plus
  `refId`, `datasource`, and `intervalMs` (15 s) and `maxDataPoints` (100) when it has none; the range is the last 5
  minutes, or twice the refresh interval when that is longer;
- an entity that `nests` a model (`nests: {model, entity}`, `healthmodels.Nesting`) counts the state of
  the entity it nests (its root, which has the model's name, unless `entity` names one) as one more own signal, named
  `nestedhealthmodel-<entity>` like Azure's. The evaluator settles a nested entity before the entities that nest it
  (`format.NestedFirst`) and waits, not ready, while a loaded nested entity has no states yet, so a restart doesn't pass
  through Unknown. A nested entity whose model or entity isn't there makes the entity Unknown, with the reason as the nested
  signal's error. The history of the entity records its changes as for any entity, with the reason "The nested entity can't be read"
  when the nested state caused it. A ring of nesting models is refused at load, as a validation error on every model of
  the ring (`format.NestingCycles`); the custom source implements `healthmodels.Nester`, so the graph, drawers, cards
  and images nest as for Azure. The nested signal's history is the recorded history of the nested entity;
- an entity can nest the root of a model of **another source** (`nests: {source, model | modelId}`; `Nesting.Source`,
  `Name`). One place finds the model, so the state and the graph agree: the evaluator (in the app) asks the datasource's
  `nestedRoot` query for each nested entity every 15 s, in a read of its own bounded to 5 s (`evaluator.Remote`,
  `customeval.Remote`; the evaluation never waits for it, and a model not read yet is not ready, so a restart writes no
  Unknown). `nestedRoot` is the source's model list and the matching roots from its poll's snapshot, and nothing else
  (no alerts, tenants or other models, unlike `modelStatus`), so nothing is called beyond the poll; the rows of every
  datasource are one model when their IDs are the same, ambiguous when they differ. What it found is in the states
  (`EntityStatus.NestedModel`), so every replica has it: the custom source puts it into the entity it serves
  (`Nesting.ModelID`) and `NestedModel` answers from there, so the graph, drawers, cards and images open the other
  source's model under the entity by its ordinary path ids. The history of its root is read through
  `Sources.EntityHistory`, the recorded copy (`custom.Remote`, `datasource/remote.go`); it is also the history of an
  entity that only nests another (no signals, no children), so its past shows from before the model was added,
  and Unknown from when the model could not be read (`NestedSince`); an entity with more has the evaluator's own. One
  failed read keeps the last good state, the second in a row makes the entity Unknown (`externalGrace`), so a blip
  writes no change and no card. A model that isn't in the source, is ambiguous by name or can't be read makes the
  entity Unknown, with the reason as the nested signal's error, and a Diagnostics line in the Entities area
  (`evaluator.NestingProblems`, from the states, so on every replica);
- the result is the first numeric field of the first frame, reduced by the signal's `reducer` (`NaN` and nulls
  skipped), then the unhealthy rule, then the degraded rule decide the state (`states.SignalState`);
- an entity is the worst of its signals and of its children rolled up by its rule (`states.EntityState`): a
  child's impact first (Limited: Degraded counts as Healthy and Unhealthy as Degraded; Suppressed: not at all), then
  WorstOf, BestOf (best known state), MinHealthy (Degraded/Unhealthy when the healthy count or percentage falls to or
  below the threshold) or MaxNotHealthy (when the not-healthy count reaches or exceeds it; Unknown children are left out
  by default, `ignoreUnknown: false` counts them as not healthy). The Limited mapping follows Microsoft's description
  of impact and is not verified against the portal. An entity with neither signals nor children is Unknown, and Unknown ranks
  lowest, as in Azure;
- an entity with one failing (Unknown) signal and one Healthy signal reads Healthy, as in Azure (Unknown ranks
  lowest); the failing signal's error shows in the signals table;
- a model's states show once every one of its signals has a result (before that Unknown, so a start doesn't record a
  burst of changes);
- a model is ready only at the end of a step, when every signal has a result and every signal's and entity's previous
  state is loaded from the store; a store that can't be read leaves it not ready and is tried again next step (a guess
  would record a false change and a new alert).
- a model that hasn't been evaluated since the start is `healthmodels.ErrNotReady` (`custom.ErrNotReady`): the views
  show Unknown, but `firedAlerts` can't answer for it. For a grace period (the larger of three checks and two minutes,
  per source, restarted by a read that works) the datasource answers no frames at all ("no data", not an
  error), the other sources' alerts included, so no open alert looks resolved. The
  main rule's `noDataState` is `KeepLast`, so it keeps its alerts (resolving them and firing again would post
  duplicate cards); when the reads work and nothing is fired, the query answers one unlabeled series at 0, which
  resolves them. The errors rule stays quiet on no data (`Ok`). After the grace period the source's not being ready
  is an error, so the errors rule fires (after its own pending period of two checks and at least a minute).
  Errors that waiting doesn't cure are errors at once: the evaluator can't read the state store (the model keeps the
  reason), or has no such model (`custom_models_dir` differs between the app and the datasource: 502 from the app's
  resource, not the 409 that means "not yet");
  The previous
  state of each entity and signal after a restart is its last stored change, however old; an alert that is still open
  doesn't expire after the retention;
- a signal whose definition changed (datasource, query, reducer, rules, interval) runs at once; entities that left
  the model are forgotten;
- changes are recorded as history, once: a change the store already has (same entity or signal, state and time) isn't
  written again, so a retried write or two overlapping instances don't duplicate it.

The datasource has no right to query datasources, so its custom source asks the app for the states and the history
(resources `custom/states?model=` and `custom/history?model&entity[&signal]&from&to`, answered as the datasource's
service account, `plugins.app:access`). `custom.Evaluations` is the interface both sides implement. If the app can't
be reached the custom model's reads fail with that error.

It's built in the app, not as one Grafana alert rule per signal: alert rules only fire or not, and don't know three
states, time grains or roll-ups.

- **One evaluator:** only the instance that holds the state's lock (`hm_lease` in the plugin's database,
  `pkg/engine/state/dblease.go`) evaluates; the others wait for it. The evaluator saves each ready model's current
  states (every entity's state and since when, every signal's last result and its time) in the plugin's database, in
  `hm_snapshots` (kind `custom-states`, one row per model, replaced when they changed and at least every 30 s; the row's
  time is when they were evaluated). An instance that doesn't evaluate (another replica, or a holder that hasn't finished
  its first round after a start) answers `custom/states` from that row while it is at most 2 minutes old
  (`evaluator.StatesStaleAfter`; a crash costs the lease time, 30 s); older, or none: not ready, as before the first
  evaluation. The history was in the database already. So every replica of a Grafana shows the same states, signal
  values and alerts ([replicas](../../install/replicas.md)).
- **Load:** one query per signal per interval. Per-signal intervals keep it down. The evaluator's timings aren't shown
  anywhere yet; its errors show per signal and as the home page's failing signals.
- **Errors:** a query that fails or returns nothing leaves the signal's state Unknown and records the error, as Azure
  shows `status.error`. The signals tables show it as the signal's result, and the signal's info (the Name cell's
  tooltip, `healthmodels.SignalInfo`: query, time grain, refresh interval) reads the shared signal fields, so a
  custom signal needs its datasource query described there too.

## History

- **Storage:** the changes are rows in the plugin's database, in Azure's shape ([database.md](database.md)): an entity's
  change is a transition in `hm_history` (previous and new state, the reason), a signal's a point in `hm_signal_history`
  (the state, the value at the change, the reason in `additional_context`), and `hm_entities` has the model's entities.
  Only changes are stored, not every evaluation, so a signal chart draws its curve from the datasource and the stored
  points only give its state changes. `EntityHistory` and `SignalHistory` read the transitions in the window and the last
  one before it, so a state older than the window still shows and nothing reads the whole history. The evaluator's
  previous state after a restart is the same last-row query. Grafana's annotations are only the notes people add
  (`azx-model:` and `azx-entity:` tags).
- **A stop is a gap:** the evaluator tells the database every 10 s that the model was evaluated (`hm_entities.last_seen`).
  When it starts and the last mark is more than 30 s old, every entity and signal that wasn't Unknown gets a transition
  to Unknown at that mark (reason `not evaluated`; just after a change stored later than the mark), and the first new states
  follow from Unknown. A settings save, which restarts in seconds, leaves none. An entity that is in the state it had
  before the stop keeps its old `changed`, so its open alert stays the same alert (the timeline has the stretch, the
  alert's ID and start are the old ones). The marks are per model: one model's failing store doesn't make the others' gaps.
- **Retention:** the app's `historyRetention` (default 400 days; [database.md](database.md#retention)).


## Alerting and discovery

- **Alerting:** the app's existing alert rule queries `firedAlerts`, which asks every source with alerts; the custom
  source (`AlertSource`) returns one alert per entity that is Degraded or Unhealthy now and has an alert for that state (the entity's `alerts:`), raised by the change into that
  state (so Degraded to Unhealthy is a new alert and the old one resolves). The rule's labels and the card are the same
  as for Azure (model, `model_id`, entity, commitment, state, severity, description, owner, fired) minus the `azure_*`
  labels (`healthmodels.Alert.NoSourceLinks`): no portal links, no Acknowledge, no Azure state. Severity is the one the entity's `alerts:` sets for the state (`healthmodels.AlertFor`; an
  entity without `alerts:` never alerts, no model-wide fallback), the description lists the signals in that state with their values. The
  Notifications setting, the owners, Mute and the watcher apply as they do
  to Azure's alerts. The `alerts` table and a commitment's active alerts come from the same changes (`Alerts`: each
  change into a state the entity has an alert for, resolved at the next change). Alerts are as late as the rule's interval (the
  datasource's "Check every") after the state change.
- **Discovery** (planned) would add entities from a query, with signal templates per
  type:
  - a Resource Graph query (resource group, tag) through the Azure Monitor datasource, like Azure's discoveries;
  - label values, such as one entity per service;
  - Resource Health from Resource Graph's `healthresources`.

## Access

The evaluator queries as the app, so a model's state can show data a viewer can't query. If that matters, a model
could get a team or role that may see it (not built).

## Building today's features so this stays easy

- **Read through `Source`.** New Azure reads belong in `pkg/engine/sources/azure`, not in a handler calling ARM directly.
  A feature only Azure has becomes an optional interface.
- **Keep the frames source-neutral.** The panel, drawer and dashboards read the frames' fields and `meta.custom`
  (`row`, `depth`, `entity`, `icon`, `typeIcon` next to `resourceType`, `nestedModel`, `nestedModelName`), never Azure-only ones. An Azure-only column (a portal link, a
  resource ID) stays optional and hidden when it's empty.
- **Don't take a model ID apart outside the sources.** Validating it (`ValidateModelID`), finding a nested entity
  (`Nester.NestedModel`), naming a model (`ModelName`) and an entity's resource type (`ResourceTyper`) are the
  source's. The frames carry the nested entity's name next to its ID, so the frontend and the app treat model IDs as
  opaque strings. Model names needn't be unique across sources: what looks a model up by name (the `azure-alert`
  link) refuses a name two models share. The Azure-only views still format Azure resource IDs (the entity details'
  resource rows, the Explore links' metric resource).
- **Name things after health models, not Azure,** in settings, tags and labels (`azx-*` tags, `model`, `entity`,
  `commitment`).
- **Gate Azure-only UI on what the source supports,** not on "it's Azure": Acknowledge, Resource Health, portal links,
  Explore links on Azure Monitor.

## Before building far

Check Grafana Cloud's own entity and SLO features, so this isn't rebuilt where they already cover it.
