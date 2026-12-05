# Azure source

The source for health models in Azure Monitor (`Microsoft.CloudHealth/healthmodels`), read from the Health Models ARM
REST API: the only source of the full model (entities, relationships, states, history). How sources fit in:
[custom-health-models.md](custom-health-models.md#model-sources). For users:
[Azure Monitor health models](../../health-models/azure.md). The Azure permissions the identity needs are in
[docs/reference/azure-permissions.md](../../reference/azure-permissions.md), with a short version in [plugin/src/README.md](../../../plugin/src/README.md) (shown in Grafana).

## Code

- `pkg/engine/azure`: the ARM client; it signs in through an `azure.Signer`. `pkg/datasource/azureauth` makes the
  datasource's from its settings with `grafana-azure-sdk-go` (`clientsecret`, `msi`, `workloadidentity`; MSI and
  workload identity also need Grafana's `[azure]` settings forwarded to the plugin); `NewHTTPClient(scope, host)` signs
  in with the same credential for another audience (Log Analytics). Locally the
  datasource uses `msi` too: `tools/msimock` answers the managed identity endpoint protocol with `az account
get-access-token`, and `msimock.go` points azidentity at it (`IDENTITY_ENDPOINT`, `IDENTITY_HEADER`) when the
  ini section names it; there is one code path from a laptop to Azure. 429s are retried. Workload identity and
  app registration are untested. `ARMOptions` makes the SDK's clients send through this client's HTTP client,
  so they need no credential of their own; their errors go through `SDKError`.
- `pkg/engine/azure/alerts`: Azure Monitor alerts (`Microsoft.AlertsManagement`, 2019-03-01, the newest GA version with
  get and change state): the list through Resource Graph (`Since`: every model's, `ForTarget`: one model's, for a rule), the GET, and the state change that Acknowledge uses.
- `pkg/engine/sources/azure`: the Azure health models source, reading through Microsoft's Go SDK (`armcloudhealth`,
  pinned in `go.mod`; `sdk.go` converts its types to `healthmodels`'). Entities, relationships, signals (pager),
  Resource Graph queries for models and alerts (`$skipToken`; validated IDs and names inlined into KQL), Resource
  Health, acknowledging. `service.go` pages history: the range is clamped to the 30-day retention, split into 12h windows aligned to the epoch (6 at
  a time, each following `nextMarker` with only `{signalName, nextMarker}`), windows that ended over 10 min ago
  are kept in the plugin's database (`hm_settled`, [settled reads](database.md#settled-reads)), then downsampled to `maxDataPoints` (avg/min/max/last; worst-of for state). Model IDs and names
  are validated, so queries can't reach other ARM paths.

## The poll

Azure is read by one poll, not by the viewers. The recorder (below) looks at every Azure model each minute, in the
instance that holds the state, and stores what the current-state queries need in `hm_snapshots`
([database.md](database.md)): the model list (`models`) and, per model, its entities with their states, its signals
(last value, state, thresholds, the signal definitions' query fields filled in) and its relationships (`model`), each
with the time it was read. The look is the one the recorder already made for the history (the entities and the
relationships), so the poll adds no read of Azure except the signal definitions (cached 10 minutes) and the model list
(one Resource Graph query a minute). The datasource's `recordModels` and `recordEntities` queries read Azure through
`healthmodels.Polled` (`PollModels`, `PollModel`), never from the snapshots, and carry the snapshot as a JSON frame the
app stores without reading.

The datasource answers from there. `azurehm.Service` is a `healthmodels.SnapshotUser`: `Models`, `Entities`, `Entity`,
`Relationships` and `WithDefinitions` read the app's resource `GET snapshot?kind&model` (`pkg/datasource/appdata`
`Snapshots`, a 5 s cache per kind and model), so `graph`, `entities`, `entity`, `signals`, `modelStatus`,
`commitments`, the variables and the model list never reach Azure for a viewer, and neither do the replicas of the
plugin. The history queries read `hm_history` as before; a range that runs up to the present is answered from the
record when it was confirmed less than `pollGrace` (2 minutes) ago, so only a poll that is late or stopped sends a
`getHistory` read to Azure.

One exception: the image of a firing alert's card (and a redraw of it while it fires) reads the `graph` query with
`fresh`, honored only for the app's own service account and only on `graph`: `Entities`, `Entity` and `Relationships`
then read Azure itself for the model and for each nested model along the failing path (two GET pages at least per
model), because the poll's states can be a minute older than the alert. Fresh reads of one model are shared for 5 s
(`sources/azure/fresh.go`), so a burst of alerts costs one read per model. A fresh read that fails is made again from
the snapshot. A recovered card's image is read from the snapshot.

- **Azure is asked** only for a model the poll hasn't stored yet (the first minute after it is added, or a nested
  model the identity can't list), and when the app can't answer (no database: logged).
- **Freshness:** the states are as old as the last read, up to one poll plus the 5 s cache. A model's graph frame
  has `meta.custom.readAt` and the `modelStatus` frame a `Read at` column (ms; `healthmodels.Polled.ReadAt`); the graph
  panel says "States as of 12 s ago" and the Commitments page says it for the oldest listed model.
- **Which datasource:** the app polls every datasource of the type. Each model has one owning datasource (below), and
  its entities, relationships and history are read through it. Each datasource's model list is a snapshot of its own
  (`hm_snapshots`, kind `models`, keyed by the datasource's UID), and a datasource answers its model list from its
  snapshot; a model's snapshot is keyed by the model ID and used only for a model in the datasource's own list, so
  one datasource never shows what another's identity read (Grafana's permissions on the datasources hold). A poll round
  that lacks a datasource's answer forgets no snapshot.
- **A failing poll:** the read of a model is made every round and its snapshot keeps its old read time when it
  fails; only the history's copy backs off after a failure (a minute doubled, up to 15 minutes), so a throttled
  `getHistory` doesn't age the states. Without a successful read for `healthmodels.SnapshotStaleAfter`
  (10 minutes, a constant: long enough to ride out a throttled minute or a deploy, short enough that an old state is
  not taken for the present) the source answers every state of the model Unknown (entities, signals, Resource
  Health), and the panel and the page say "Not read for 12 min: the states are Unknown". Diagnostics (Models area)
  has a line for the model, a warning at first and an error from the tenth minute; a failing model list is an error
  on the Plugin area, because then no model is read. The alerts query for Grafana alerts (`firedAlerts`) fails for a
  model whose snapshot is that old instead of reading its Unknown states, so its alerts are held and not resolved
  (no false Recovered cards).
- **Stays live:** the signal value charts (metrics, Log Analytics; a PromQL signal through a Prometheus datasource of Grafana on its workspace, [signal charts](signal-charts.md#promql-a-prometheus-datasource-on-the-workspace)), Resource Health, Azure alerts and Acknowledge,
  and the data annotations ask Azure when a viewer asks, except for the time that has settled: that comes from the plugin's database ([settled reads](database.md#settled-reads)), so only the live edge is asked for. The resources' tenants (for portal links) are cached for an
  hour, the alerts' reads for 15 s (failures too; the cache is per datasource instance, so after Acknowledge another
  replica shows the old alert state for up to 15 s). A live read waits at most 10 s (`core.LiveReadTimeout`; 15 s for a
  whole history range from Azure) and the page answers without it, with the notice the code already gives for a failed
  read; an alert read of a page that fails because Azure is slow, throttled or down answers with the alerts last read
  of the same scope (the model and entity, or all models, whatever the time range) when they are at most 5 minutes old
  (`staleAlertsFor`) and reach back as far as asked, filtered to the range asked; the last good reads are kept apart
  from the 15 s reuse, so they survive its wipe and a range that moves every minute. Acknowledge drops the model's and
  the all-models read, so an acknowledged alert never shows its old state. Without such a read, or older, it is the
  error. An alert rule's read (`firedAlerts`) waits 30 s, is never answered from the reuse or from an older read, and
  its failure is an error (the rule's error state), never an empty list; nothing a rule's failure does reaches the
  cards, which close only when Grafana's Alertmanager no longer has the alert (`ending.go`) and the model can be read.
- **One Resource Graph read for all models' alerts** (`pkg/engine/sources/azure/alertsall.go`): the alerts of a model for a
  page, a tab or a panel (`Alerts`) are filtered out of one list of every Health Model alert the identity can read, fired
  and resolved, from the start of what the widest asker of the last five minutes needs (a longer range grows it). The list
  is one entry per datasource instance, replaced by every read that works (each starts at the widest ask of the last 5 minutes, so a steady 24 h view is one read per 15 s), whatever the number of models, views and
  hours, so a page, a model's tab, the counts and the dashboards' panels share one read. It is read on a context of its
  own (60 s), not on a page's 10 s, and at most one runs: an asker who needs a longer range records it and waits, and the
  next read is for it; a read that fails is remembered for 15 s (the gate's own throttle for 5 s), one that runs out of its budget for 30 s, and a panic in it
  is a failure. A page waits for it up to two thirds of its time, then gets the last good list (up to 5 minutes old, with
  its age). Only a page of one model that merely found the read busy asks for its own model's alerts (`ForTarget`), through
  the model's cached read (15 s reuse, its error, the last good list); a page of many models never reads per model. The Firing view's reads (`AsFiringOnly`)
  are the fired alerts' (`FiredAlerts`), a smaller read. A list that runs past the pages one read follows (50 of 1000) is
  the newest alerts and says so (a notice "showing the newest N alerts", and the cut counted as a failed read of its
  own kind on Diagnostics). The datasource's `alerts` query takes `modelIds` for the models of a datasource in one table
  (a `modelId` column; a model that fails is named in one notice, blank IDs are left out); a list answered with the last
  good read carries a notice with its age and why ("Azure throttled the alert read; showing the list from 2 min ago"),
  (an info notice, a warning for a cut list, on the alerts table only), and every frame of a query that used one has
  `meta.custom.alertsAgeSeconds`, which the graph panel says as "Alerts as
  of 2 min ago". An alert rule's read of a model (`AsRuleRead`) asks for the model alone; `firedAlerts` is its one query
  for all.
- **Which model an alert belongs to** (`pkg/engine/sources/azure/alertmodel.go`): Azure names a model in an alert's
  `targetResource` and in the alert's own ID by the resource group the model had when the alert rule was made, and
  keeps it after the model moves to another group. An alert belongs to a model when the full ID matches (case
  insensitive), else when the subscription and the model name (the last segment) match and exactly one model of that
  name is listed in the subscription; two models of one name leave their alerts unmatched. Every read that returns
  alerts (the shared read, `FiredAlerts`, a rule's and a page's `ForTarget`, whose query takes the alerts of the model
  and of any model of its name in the subscription and decides in Go) sets the alert's `ModelID` to the matched model's
  current ID, so cards, incidents and links use the model as it is listed. The alert's own `ID` stays as Azure returns
  it. Acknowledge accepts an alert whose target matches a visible model the same way. A firing alert that matches no
  listed model is read again whenever Diagnostics is asked (`healthmodels.AlertMatcher`, the datasource's
  `unmatchedAlerts` query, a line in the Models area for Editors and Admins): nothing is kept in memory. The list of
  models comes from the poll's snapshot, so the match costs no extra Azure read in steady state. When the list can't be
  read or is empty, alerts match by the full ID only (the model a page asks for counts by its ID alone), and the
  Diagnostics read fails with the list instead of calling every alert unmatched. A moved model's settings and history
  are not carried to its new ID.
- **Acknowledge on a moved model's alert**: the alert's path names the old group, which answers 404, so `AlertByID` and
  Acknowledge answer one message (the alert names the model's old resource group; acknowledge it in Azure) and change
  nothing. There is no fallback to the subscription path.
- **An alert's path under the old group**: Resource Graph's alert ID names the old group, and a GET at that path
  (`…/resourcegroups/<old>/providers/microsoft.cloudhealth/healthmodels/<name>/providers/Microsoft.AlertsManagement/alerts/<guid>`)
  answers 404 ResourceNotFound because the model is no longer there. The same alert read under the subscription
  (`/subscriptions/<sub>/providers/Microsoft.AlertsManagement/alerts/<guid>`) answers and names the old target.
- **The Resource Graph quota** (`pkg/engine/azure/graphquota.go`): Resource Graph allows a user about 15 requests per 5 s
  and says what is left in `x-ms-user-quota-remaining` and `x-ms-user-quota-resets-after` (Learn: "Guidance for throttled
  requests in Azure Resource Graph"). The client's page and background requests go two at a time at most and wait for the
  reset when 3 requests (`graphReserve`) are left, or for the `Retry-After` of a 429, so the last of the quota is the rules'
  reads, which never wait for the gate. A page that waits longer than it has (in the queue or for the reset), or over 15 s,
  gets a 429 at once (`ThrottledByQuota`), which it answers with the last good read; such an answer, a deadline or a
  cancel is never kept as the answer for the next read.
- **The breaker** (`pkg/engine/azure/breaker.go`): one slow read is not "unreachable". It opens after three requests in a
  row that couldn't reach Azure: no connection (dial, DNS, TLS, a reset), no response headers within 30 s whatever the
  caller's own limit is, a 502, 503 or 504. Never counted: the caller's deadline or leaving (a page's 10 s included, and a
  deadline while a body is read), a failure to get the sign-in token (the sign-in error is what is shown; it is logged
  and counted as `auth`), any answer of Azure (a 403 or a 429 closes it). It stays open 10 s, doubling to a minute with
  each probe that fails; requests admitted before it opened don't count when they fail later. While it is open the live
  reads of the pages and the background fail at once with "Azure could not be reached a moment ago" and the history
  answers from the record without its tail; a rule's reads always go to Azure. After the cool-off one request is the
  probe. A 429 whose `Retry-After` is longer than the read has left is answered at once, not waited for.
- **The sign-in gate** (`pkg/engine/azure/tokengate.go`, wired by `pkg/datasource/azureauth` for managed identity,
  workload identity and app registration, not for the user's identity): the token source is asked through a gate. One
  attempt per audience is on at a time, with a bound of its own of 45 s, so a slow but healthy identity still delivers
  its token, which lands in the SDK's cache for the next read. The reads wait for it at most 3 s from its start; later
  reads fail at once with "Azure sign-in is not available: no token within 3 s (managed identity)" while the attempt
  goes on (the identity client alone retries for 20 s or more against an endpoint that is down, and each read waited
  for that on its own). An attempt that really fails is remembered with its reason, a kind (connection refused, timed
  out, "the token request was refused: HTTP 401, AADSTS…"), never the client's text with its addresses and IDs (that
  is at debug level), until a token comes; for 10 s, doubling to a minute, reads fail at once with it, then the first
  read is the next attempt. An alert rule's reads never take the remembered failure: they start or join an attempt and
  wait as long as their own limit; when that limit (or the transport's wait for headers) ends first they get the sign-in error too, so no wait on the sign-in ever feeds the breaker. While an attempt runs in the cool-off, a page's read gets the remembered reason. A sign-in failure is not counted as a failed read. Diagnostics has one Critical line
  for it (`sourceSignIn` frame, `healthmodels.SignInReporter`) and drops the lines that only repeat it. A custom model
  never asks for a token.
- **Classes and places:** every request is a page's, the background's (the recorder's `record*` queries and the poll,
  `healthmodels.AsBackgroundRead`) or a rule's (`AsRuleRead`). The background has four requests in flight at once; that
  caps the requests inside one model's read (its pages, its signal definitions) and the poll's. The recorder reads the
  models one after another and stays so, so the limit isn't what keeps a round from a page: the rounds' share is.
- **Slow reads:** a request that fails, or takes more than 5 s, is logged as a warning ("An Azure read was slow or
  failed": kind, class, ms, status, reason, attempt; the kind is the API and its action, never a resource), at most one
  line in 5 s per kind and reason; one of 1 to 5 s is logged at debug level. Every request is counted per minute and kind
  as Requests, Slow (1 s or more), Failed (no answer: a failure, a throttle, the caller's limit) and Over (answered after
  10 s); the last hour's counts are the datasource's `sourceReads` query, which holds kinds and counts only, so it is
  open to everyone who can query the datasource. Diagnostics has a Plugin line from five Failed or Over reads in an
  hour (a read counted once; Slow alone is no line).
- **Counting:** every request the datasource's Azure clients send is logged at debug level ("Azure request": method,
  host and path) and the last hour's count is logged hourly ("Requests to Azure in the last hour").

## The history copy

Azure keeps 30 days of history and allows no query across a model, so the app copies it into the plugin's database
(`hm_history` for an entity's `getHistory` transitions, `hm_signal_history` for a commitment's signal changes,
`hm_entities`: [database.md](database.md)) and every view reads it from there. The recorder (`pkg/features/recorder`)
runs in the instance that holds the state and reads through the datasource's `recordModels`, `recordEntities` and
`recordHistory` queries, which go to the source itself (`healthmodels.HistoryCopier`), as the datasource's Azure
identity. Nothing else about the Azure access changes: the reads are the same `getHistory` and `getSignalHistory`, so
no new permission.

- **First sight of a model:** the last 30 days (less a 10 minute margin) of every entity, in one `getHistory` read per
  entity. An entity without a transition in that time gets one baseline row at the start of the copy, with the state
  it held. The signals of the commitments get 24 hours.
- **Every minute:** the model's entities and relationships are listed (two calls). An entity's history is read again
  only when its state isn't the one recorded, or its signals' states aren't (commitments), or 30 minutes passed since
  its last full read (`hm_entities.reconciled_at`, in the database, so a restart or a settings save doesn't move it; for a
  change that changed back between two looks), from 5 minutes before the point it continues from. A commitment's signal
  the source lists in a state its history doesn't have is read once for that listed state, not at every look.
  Storing is idempotent. A look that fails backs off a minute doubled for each failure in a row, up to 15 minutes, and
  an entity that failed isn't marked seen, so it is read again from where it was.
- **After a stop:** an entity last seen more than three looks ago is read from `last_seen` (5 minutes before it),
  at most 30 days back; signals at most 24 hours.
- **Calls to Azure per hour and model:** 120 for the listings, plus per entity 2 reads for the 30-minute check, plus a
  read for each change of state, plus per signal of a commitment 2 reads for the 30-minute check and one per change.
  A model of 50 entities with 5 commitments of 4 signals each costs about 120 + 100 + 40 = 260 calls an hour at rest.
- **Reading:** `history/entity` of the app answers from `hm_history` when the entity's `first_seen` is not after the
  window's start and its `last_seen` is less than 5 minutes ago, and says both times. A window that ends after
  `last_seen` gets Azure's tail from 5 minutes before it, one `getHistory` read cached 60 s per entity; a window within
  the tail, or a record that doesn't cover the window, is read from Azure whole, as before. The source's retention
  (what the views gray out) is Azure's 30 days, or as far back as the record goes when that is further. The signal
  value curves (the charts) always come from Azure.

## Upgrading the API version

One API version is pinned, and it's upgraded on purpose: a new version can change the responses' shape, and Azure keeps
old versions working for years. GA versions only; a preview goes behind a setting, when a feature needs it. Today the
Health Models API is 2026-11-01 (`azurehm.APIVersion`, the version of `armcloudhealth` v1.0.0) and the alerts API
2019-03-01 (`alerts.APIVersion`).

- **Recorded responses.** `pkg/engine/sources/azure/testdata/recorded/` holds real, anonymized responses of the test model
  `example-shop`, replayed offline; the goldens show what an upgrade changes, `*-unparsed.json` the fields we ignore. The
  Storage account's and Catalog API's signals take their query from signal definitions, one of each kind
  (`stack/models/azure/signaldefinitions.tf`), so the recordings cover them.
- **The SDK.** Microsoft's Go SDK, `armcloudhealth`, pinned in `go.mod`, sends through our authenticated HTTP client;
  `sdk.go` converts its types. Resource Health may move to `pkg/engine/azure/resourcehealth` the same way as the alerts.
- **The routine.** Dependabot (`.github/dependabot.yml`) opens weekly pull requests for the Go modules (the Azure SDK
  grouped, so a new API version arrives with its SDK release), npm and the Actions; CI runs on each. An Azure SDK
  upgrade also re-records the responses and runs against `example-shop` before it's released.

## The REST API

Reference: https://learn.microsoft.com/rest/api/health-models/

- Health Models 2026-11-01 (the SDK's types: `go doc` on `armcloudhealth`), Resource Health 2025-05-01 and Alerts Management 2019-03-01 (their Learn REST pages). Check
  field names there before reading new ones: signal fields (`displayName`, `dataUnit`, `evaluationRules`) are on
  the concrete signal types; `DependenciesSignalGroupV2.unit` says whether thresholds are counts or percentages;
  Resource Health spells `occuredTime`.
- `Microsoft.CloudHealth/healthmodels`, api `2026-11-01`. Children: `entities`, `relationships`,
  `signaldefinitions`, `discoveryrules`, `authenticationsettings`.
- Entity `properties`: `displayName`, `healthState`, `impact` (`Standard|Limited|Suppressed`), `healthObjective`,
  `icon.iconName`, `canvasPosition`, `alerts` (the alert configuration, not fired alerts),
  `signalGroups` (`azureResource` with `azureResourceId` and `resourceHealth`; `azureLogAnalytics`,
  `azureMonitorWorkspace`, `external`; `dependencies` is the roll-up rule `WorstOf|BestOf|MinHealthy|MaxNotHealthy`).
- Signal: `name`, `displayName`, `signalKind`, `status {healthState, value, reportedAt, error, additionalContext}`,
  `evaluationRules.{degradedRule,unhealthyRule} {operator, threshold, sensitivity}`; `Dynamic` ignores `threshold`.
- `POST …/entities/{name}/getHistory {startAt, endAt, top}`: state transitions `{occurredAt, previousState,
newState, reason}`; may include the last change before `startAt`.
- `POST …/entities/{name}/getSignalHistory {signalName, startAt, endAt, top, nextMarker}`: newest first, `top` at
  most 1000. History is kept 30 days.
- `POST …/entities/{name}/getDataAnnotations {startAt, endAt, top, nextMarker}` (`top` at most 100; startAt within
  30 days, like the history): `annotations[] {annotationId, createdAt, annotationDetails {key: value}, description}`.
  `nextMarker` can't go with startAt/endAt. The service reads every entity of the model, 6 at a time, for a model-wide
  query; an entity that answers 404 is left out then. The note's time is `createdAt`.
- A nested entity is an Azure resource entity whose `azureResourceId` is a health model (optionally
  `/entities/<name>`), plus a signal Azure adds, `external` `nestedhealthmodel-<GUID>`, with the nested root's
  state. The root entity has the model's name.
- Alerts are Azure Monitor alerts: `alertsmanagementresources | where type =~ "microsoft.alertsmanagement/alerts"`;
  `essentials.targetResource` is the model ID, `monitorService` `Health Model`; `context.entityName`.
- Test models:
  - Find the models of a tenant with `resources | where type =~ "microsoft.cloudhealth/healthmodels"`.
  - **Our test model** (`stack/models/azure/`, deployed with Terraform): "Online shop", 11 entities, three commitments (Checkout
    with a health objective, Product search, Sales reporting), a shared child, a suppressed entity, Azure
    alerts on every commitment without action groups, every signal kind, and the entity "Payments", which nests a model
    under Checkout, which has a commitment of its own (Card payments). Change states with `./signals.sh report <entity> Unhealthy` (reports expire),
    `./signals.sh storage-requests N`, `terraform apply -var catalog_latency_ms=3000`. It is the model `example-shop`
    (+ `example-shop-payments`); `signals.sh` reads it from `terraform output` in `stack/models/azure/`.

## Several datasources

A Grafana can have several AzX Health Models datasources: one per identity (an app registration per tenant), or one
identity that reads several tenants. The app reads them together (`pkg/platform/dsroute`).

- **The union.** Owners and subscriptions (`features/models`: `listed.go`), pruning (`prune.go`) and the maintenance
  windows' model names ask every datasource for its model list and take all of them. The union is **partial** when a
  datasource can't be queried (an HTTP error, no permission), says its own list is partial, or answers with no model at
  all (a lost permission looks like that), and a partial union prunes nothing; a model that no list has is then not
  "unlisted" but an error (the model may be the failing datasource's). Diagnostics has a Plugin line for each such
  datasource (`Router.Problems`), so a paused clean-up shows which datasource and why. Removing a datasource in Grafana drops its models
  from the union, and their settings (owner, subscriptions, notifications) are pruned after the usual 30 days. Owners
  and pruning always use the same union, so what can be set is never what is pruned.
- **One owning datasource per model.** The route (`Routes`) is the first datasource, in the order *the provisioned
  datasource (`ids.DatasourceUID`), then by UID*, whose model list has the model. It never depends on health, time or
  the process: the same lists draw the same routes after a restart or in another instance. A datasource that fails or says
  its list is partial keeps the models it listed before (and after a restart, the models the poll stored for it), and one
  missing from Grafana's datasource list keeps them for two more reads, so a blip or a restart doesn't move a model.
  The routes are read in the background once a minute, not under a caller's lock or context. Custom models are in every
  datasource's list, so they route to the first like any other. A model no datasource lists routes to the provisioned
  one.
- **Who goes through the route.** `Client.QueryFramesBetween` sends a query with a `modelId` to the model's owner;
  the recorder's entity and history reads, the card images, Resolve's `firedAlerts` read and the notifier's graphs go
  that way. The recorder's model list, Diagnostics and the model lists above ask every datasource (`QueryFramesAll`,
  `ModelLists`); Diagnostics keeps a model's first row, which is its owner's. Keys stay by model ID only (owners, mutes,
  maintenance, cards).
- **The pages.** `src/datasourceRoute.ts` has the same order, so the merged lists (`pages/Models/tenants.ts`) show a
  model once, from its owner, and the team and maintenance forms offer every datasource's models and read a model's
  entities through its owner. The Acknowledge page, whose link names only the alert, reads the alert through the
  datasources in that order and acknowledges through the first one that has it.
- **The alert rules.** Every datasource has its own rule set (alerts, errors) on the models it owns: the `firedAlerts`
  query carries `owned`, and the datasource asks the app which models it owns (`GET routes?datasource=`, `dsroute.Register`,
  read by `appdata.Routes`). So no alert fires twice, custom models (listed by every datasource) belong to the
  provisioned one, and a datasource that owns nothing still reads its Azure source, so its errors rule alerts when it
  can't read. Details: [alerting.md](alerting.md#rules-pkgfeaturesinstall).
