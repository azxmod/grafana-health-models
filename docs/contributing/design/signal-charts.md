# Signal charts

The `signalData` query draws a chart per signal (the library panels and people's own dashboards use it), with the signal's Degraded and Unhealthy thresholds. It
draws the data behind the signal where the source can read it, over whatever time range the dashboard has, and the
values the health model recorded (Azure keeps those 30 days) where it can't. The recorded states are the Timeline
tab above the charts.

## The query type

The panel has one target, `signalData` (model, entity, signal). Two things can answer it, and the datasource's
frontend picks:

1. The frontend asks the backend which one with the `signal-query` resource (`GET …/resources/signal-query?modelId=&entity=&signal=`,
   `pkg/datasource/signalchart/signalchart.go`). The reply has the signal's title, unit and thresholds (Grafana field
   config, the state colors from `STATE_COLORS`) and one of:
   - `datasource` and `query`: the signal has a datasource of its own (custom models). The browser runs that query
     on that datasource (`src/datasource/signalData.ts`, `DataSource.query`), and puts the unit and thresholds on the
     number fields of the result.
   - `reads: true`: the source reads the data itself (Azure). The browser sends the `signalData` query to the backend
     (`history.Views.signalData`), which returns one frame, `Time` and `Value`, with the same unit and thresholds.
   - `note`: the signal has no chart, and the note says why (a source without signal queries; a signal with no
     recorded values either). The panel shows one point with no value, named by the note, so the legend reads "not
     charted: …" (Grafana has no text of a frame's own for an empty panel, and an empty frame draws an empty axis),
     and the note is a notice too. The legend is on for the same reason: it shows the series' name, which says when
     the values are the recorded ones or the buckets are larger than the signal's window.
2. The thresholds are the ones the signal's table uses (`signalThresholds`), so the lines on the chart and the
   Signals table agree.

### Why the browser runs a custom model's query

A dashboard panel can't switch its datasource per data row, and every signal has its own. The alternatives:

- **The backend runs the query through Grafana's `/api/ds/query`.** The datasource would need a service account with
  `datasources:query` (a change to `plugin.json`, so a Grafana restart, and a permission every installation grants
  to a plugin that could then query every datasource). A viewer would see data from datasources they can't
  query themselves.
- **The browser runs it.** The viewer's own permissions apply, no new permission is granted, and the nested
  datasource's frontend (Prometheus, TestData, …) does the work it was built for. The price: the `signalData` query
  of a signal with its own datasource works in dashboard panels and Explore, not in an alert rule, which only runs
  backend queries. Alert rules on a signal's data would use that datasource directly.

The app's evaluator, which runs custom signals for the model's states, stays as it is: it queries as the app's
service account (`pkg/features/customeval`).

## Sources

`healthmodels.SignalQuerier` (`DataQuery`) says how a source's signal is charted. `healthmodels.SignalDataReader`
(`SignalData`) is the source reading it itself. Both are optional interfaces: a source without them has no charts,
and the reply carries the note "not charted: this model's source has no signal queries".

| Source | Signal | Charted by |
| --- | --- | --- |
| Custom | any (a datasource and a query) | the browser, on the signal's datasource |
| Azure | Log Analytics query | the backend: the query replayed per point on the entity's workspace |
| Azure | Azure resource metric | the backend: Azure Monitor metrics of the entity's resource |
| Azure | PromQL query | the browser, on the Prometheus datasource of the signal's workspace, with the recorded values next to it |
| Azure | everything else, and the ones above when they fail | the backend: the health model's recorded values |

The Azure source's `DataQuery` always answers `reads: true`. A frame's value can be NaN (a point that couldn't be
read), which `signalDataFrame` turns into a null: a gap in the line, not a zero.

## The Azure rules

One rule per data source, the simplest that is exact.

`pkg/engine/sources/azure/signalquery.go` turns a signal definition into a query, as data (`TranslateSignal`: a `SignalQuery`
with the kind, the resource or workspace, the metric or the query text, the time grain), or a reason it can't. It
reads nothing, so "Import an Azure Monitor health model as a custom model" uses it too, and its tests run on the
recorded responses (`testdata/golden/signal-queries.json`: the test model's Storage account and Catalog API signals,
one of each kind). `signaldata.go` (`Service.SignalData`) runs what it says as the datasource's own Azure identity,
the same sign-in as the model reads.

### 1. Log Analytics: replay

The signal's **unchanged** query runs once per chart point with `set query_now = datetime(<point>);` in front. The
`set` statement ([Learn](https://learn.microsoft.com/kusto/query/set-statement)) and the `query_now` request property
([Learn](https://learn.microsoft.com/kusto/api/rest/request-properties)) override `now()`, so `ago(5m)` in the query
is the window before the point. Microsoft Sentinel's scheduled rules use the same statement: an alert's query in
Microsoft's [Security-Copilot workshop sample](https://github.com/Azure/Security-Copilot/blob/main/Technical%20Workshops/Custom%20Plugin%20Workshop/Task05_KQL/Sentinel_Incident.json)
starts with `set query_now = datetime(…)`.

- **The window**: a signal with a time grain is evaluated over that window, so the request's `timespan` is the window
  ending at the point. A signal without one ("If not specified, the KQL query must define a time range", the SDK's
  `TimeGrain`) gets no `timespan` (`azure.QueryLogs` with a zero start), and `query_now` alone moves its own time
  range; 5 min is then only the step between points.
- **The value**: the first row's value column (`valueColumnName`, else the first column, as the SDK defines it); a
  value that isn't a number is no value, a gap. No query is rewritten, so the replay covers any query.

Checked on the test model's Storage account (failed blob reads, 5 min, recorded by the model at 18:34:13 UTC as 2):
`set query_now = datetime(2026-11-01T18:34:13Z); <query>` over the window gave 2, as did the query without the
`set` over the same `timespan`; at 18:20:07 both gave 0. A query with `ago(5m)` and no `timespan` gave 2 as well.
Where the replay differs from a recorded value, the recorded one saw the logs that had arrived by then (one point,
18:33:12, recorded 0 and replays 2: logs arrive late).

- **Points**: at most 48 per chart, multiples of a step that is a multiple of the signal's window (so aligned to the
  evaluation window and to the epoch, which keeps cache keys stable between ranges), none after now.
- **Concurrency**: Log Analytics throttles per user, and the datasource is one user for every viewer and panel. Its
  limits ([Learn: Azure Monitor service limits](https://learn.microsoft.com/azure/azure-monitor/service-limits),
  Log Analytics user query throttling): 5 concurrent queries per user, 200 queued, 200 requests per 30 s. One
  semaphore on the `Service` lets at most 4 replayed queries run at once, whatever the chart or viewer, and
  singleflight per point makes the same point asked for by two panels or viewers one request. A 429 is retried after
  its `Retry-After` (`pkg/engine/azure/logs.go`).
- **Settled points**: a point that is 15 min old (logs arrive late) is kept in the plugin's database
  (`hm_settled`, [settled reads](database.md#settled-reads)), keyed by the workspace, the query, the value column and the
  time grain (a changed query starts a series of its own) and the point, once the whole replay has succeeded. A point
  with no value is kept too; a point that failed for a transient reason is not. The next chart, after a restart or on
  another replica, asks Log Analytics only for the points it doesn't have.
- **Failure**: a point whose request fails for a transient reason (5xx, network) is a gap. A 4xx other than 429 (a
  missing Log Analytics Reader role, a query that doesn't parse) stops the replay, and the chart uses rule 3 with the
  error in the note if there are no recorded values either. It is remembered 5 min per (workspace, query), so a
  refresh doesn't send the failing requests again. When no point has a value the replay fails as a whole.
- **Sign-in**: the Log Analytics API takes a token for another audience (`https://api.loganalytics.io`) than Azure
  Resource Manager. `azure.NewClient` builds a second authenticated HTTP client for it with the datasource's
  credentials; `Client.HasLogs` says whether there is one. Without it the signal is charted by rule 3.

### 2. Metrics: the metrics API, combined exactly

The SDK's `armmonitor` `MetricsClient.List` (a GET) over the entity's resource, with the signal's namespace, metric,
aggregation and dimension filter. The time grain is the signal's, raised to the panel's interval, and to the smallest
grain the metrics API has that gives at most 600 points. A filter that matches several series is combined per bucket
(`combineSeries`): Total and Count are summed, Minimum is the smallest of the minimums, Maximum the largest of the
maximums, Average the sum of the totals over the sum of the counts. A signal with a dimension filter (several series
are possible) asks for an average together with Total and Count; one without asks for its own aggregation alone. A
metric that refuses the combined request (400) is asked again for the average alone, and one that gives no totals and
counts for an average of several series can't be combined: rule 3 applies. The range is read in windows of 96 buckets
aligned to the epoch; the windows that ended 15 min ago or more are kept in the plugin's database and a chart asks the metrics API only for
the rest (one call for the windows it lacks).

Thresholds are per the signal's own window, and a bucket can be larger: Total and Count are scaled by window /
bucket, and the series' name says "per 5 min, averaged over 15 min buckets". Average, Minimum and Maximum stay as they
are, and the name says "15 min buckets".

### 3. Everything else: recorded values

External signals, a signal whose entity lacks the resource or workspace, a PromQL signal with no Prometheus datasource, and a replay or a metric read that failed: the values the health model
recorded for the signal (`getSignalHistory`, which the Timeline reads), numbers only, named "recorded by the health
model" in the legend. Only a signal with no recorded values in the range is a `NotChartedError`, shown as a note that
says why the query couldn't be used.

### PromQL: a Prometheus datasource on the workspace

The source's `DataQuery` for a PromQL signal (`pkg/engine/sources/azure/signalprom.go`) answers like a custom model's
signal: `datasource` (type prometheus, a UID), `query` (`expr`, a range query) and `recorded: true`. The browser runs the
query as the viewer, and, next to the line, sends the backend the `signalData` target for the recorded values (a
request of its own; if it fails the line stays). The datasource is found:

1. The datasource's setting `prometheusDatasources` (workspace resource ID to UID) wins; it is also how to choose among several matching datasources.
2. Else the Prometheus datasource whose URL has the host of the workspace's `prometheusQueryEndpoint`. The workspace
   is read with one GET (`Microsoft.Monitor/accounts`, cached 10 min), the datasources through the app's resource
   `GET prometheus-datasources` (`pkg/features/promsources`, read with the service account's `datasources:read`, cached
   1 min, a failure 30 s; the datasource's own service account has no such permission). Several datasources with the
   endpoint's address: the first by name wins. A read that fails is logged with its detail; the chart shows a fixed
   sentence, never the error's text (it can carry resource names and Grafana's internal address).

With none the answer is `reads: true`: the recorded values, and the frame carries a notice (no error) that says to add a Prometheus
datasource on the workspace in Connections, or name it in the setting. The entity Timeline's signal row draws the same line next to the recorded one: the `entityTimeline` frame of the signal says `meta.custom.live` (datasource and query; `pkg/datasource/history/live.go`) and the datasource's frontend adds its points as `meta.custom.livePoints` (`DataSource.withLiveLines`), drawn by `SignalChart`; without a datasource the frame says `liveNote` and the row shows it as one line. The signals table's Explore link opens Explore on the
datasource with the same `expr` (`core.Explore`: any signal whose source's `DataQuery` returns a datasource and a query, a custom model's signal too, and which the Azure Monitor datasource doesn't link); without a datasource there is no link. The
settled reads do not apply: the browser's query goes to the datasource, not through the source.

A custom signal's chart is the query's raw series. The model's state comes from the signal's reducer, so the two can
differ.

## Permissions

Metrics need `Microsoft.Insights/metrics/read` on the entity's resource (Reader, Monitoring Reader). A KQL query needs
`Microsoft.OperationalInsights/workspaces/query/*/read` on the workspace (Log Analytics Reader, Log Analytics Data
Reader; Reader's `*/read` covers it). The recorded values need `getSignalHistory`, the permission the Timeline needs already. The datasource's identity usually has Reader on the resources already; the
workspace needs a role of its own where it doesn't. They're listed in `docs/reference/azure-permissions.md` and `plugin/src/README.md`.

## Not built

- The recorded values next to the replayed or metric line (they are next to a PromQL line).
- Charts through Grafana's Azure Monitor datasource (planned: importing a model as a custom model).
- Charts for custom signals through alert rules.
