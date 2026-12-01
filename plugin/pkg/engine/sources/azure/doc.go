// Package azurehm (directory pkg/engine/sources/azure; named azurehm, as
// its importers also import pkg/engine/azure) is the source for Azure health models: it reads Azure Monitor health models
// (Microsoft.CloudHealth/healthmodels) through Microsoft's Go SDK (armcloudhealth) and Resource Graph, as the
// datasource's Azure identity (pkg/engine/azure). Schema: https://learn.microsoft.com/rest/api/health-models/ (field types: go doc on the SDK's
// armcloudhealth; the API's facts in the health-models-api skill).
//
// Start here: service.go (Service, every optional feature of healthmodels.Source), signalhistory.go (SignalHistory: the paging), model.go
// (models, entities, relationships, signals), sdk.go (the SDK's clients per subscription; its types converted to
// healthmodels'), api.go (APIVersion, validated IDs), then one file per feature (acknowledge.go: the rules, the alerts
// themselves are pkg/engine/azure/alerts; annotations.go; resources.go: the entities' Azure resources (nested models, resource types, tenants, Resource Health); signal definitions in model.go;
// cache.go ttlCache, the one expiring cache (signal definitions, entity histories, annotations, tenants, Prometheus endpoints, replay failures: each value has its own ttl); the signal history windows, chart points, annotations and Resource Health events of settled time are read through healthmodels.ReadSettled from the plugin's database, service.go's SetSettled). unavailable.go is the source when Azure isn't configured: every feature answers with
// the configuration's error, so custom models still work.
//
// Recordings: testdata/recorded/<API version>/ holds the raw response bodies of every read this package makes
// (models, entities, relationships, a nested model, entity and signal history over two windows and three pages,
// annotations, alerts, one alert GET, Resource Health, tenants), recorded from the test model example-shop and
// anonymized (GUIDs, resource groups, emails), with manifest.json (API versions, date, the recording's clock, each
// request). replay_test.go feeds them through a RoundTripper into the real Service and compares what it returns with
// testdata/golden/ (`go test ./pkg/engine/sources/azure -update` rewrites them; the diff is what a change did). The
// *-unparsed goldens list the response fields our types ignore, so a new API version's additions show up. A request
// that isn't in the manifest fails the test: that is how a changed path, query or body shows (a body is compared as
// JSON with sorted keys, as the SDK writes it). File names: recorded/<API version>/<operation>[-<entity>[-<signal>]]-<NN>.json
// (NN the page or repeat; e.g. entity-history-checkout-01, annotations-web-01, signal-definition-storage-transactions-01)
// and golden/<operation>[-unparsed].json, the operation in kebab-case and the same word in both. To re-record
// (read-only, about 10 s; the clock moves, so the goldens change too):
//
//	go test -tags record -run TestRecord ./pkg/engine/sources/azure
//	go test ./pkg/engine/sources/azure -update
//
// (the recorder gets its token from `az account get-access-token`, so it needs `az login` on the tenant of the test model).
//
// example-shop's Storage account and Catalog API signals take their query from signal definitions, one of each kind
// (stack/models/azure/signaldefinitions.tf), so the recordings cover Signal Definitions - Get.
// Re-record when the 14 h signal history would span three 12 h windows (within 2 h after 00:00 or 12:00 UTC).
//
// snapshot.go is the poll's side here (docs/contributing/design/azure-source.md#the-poll): Models, Entities, Entity, Relationships and
// WithDefinitions answer from the snapshots the app's poll stored (healthmodels.Snapshots, set by the datasource) and
// ask Azure only for a model with no snapshot or when the app can't answer; PollModels and PollModel are the reads of
// Azure itself that the poll stores (definitions filled in); a snapshot older than healthmodels.SnapshotStaleAfter
// answers every state Unknown. A ctx marked healthmodels.AsFresh (the graph query's `fresh`, which the alert card images use) skips the snapshots in Entities, Entity and Relationships: the poll runs once a minute, so its states can be a minute older than the alert, and the image of a firing alert must show the model as Azure has it now, the nested models included. alertsall.go answers a model's alerts from one shared read of every model's (the page, a tab and the panels share it); alertcache.go reuses the alerts' Resource Graph reads for 15 s and keeps the last good read of each scope (model and entity, without the time range) for 5 minutes, which a page that can't read is answered with (Acknowledge drops the model's), resources.go the tenants for an hour and the resource types Resource Health refused (422 UnsupportedResourceType; a health model is never asked: ResourceHealthCovers, healthmodels.ErrResourceHealthUnsupported), live.go asks the Azure client's breaker (pkg/engine/azure) whether Azure is unreachable (three requests in a row that couldn't reach it; the live reads then fail at once; an alert rule's read, healthmodels.AsRuleRead, is exempt from the reuse, the last good read and the breaker).
//
// Must not import: pkg/datasource, pkg/app, pkg/engine/sources/custom.
//
// Invariants: Azure is read-only (GET, getHistory, getSignalHistory, getDataAnnotations, Resource Graph); the one write is
// acknowledging an alert (Alerts_ChangeState, in pkg/engine/azure/alerts), for approved tenants only. The SDK is pinned in
// go.mod to APIVersion and its clients get no credential of their own: they send through the azure.Client's HTTP
// client, which authenticates, with resource provider registration off (it writes); their errors go through
// azure.SDKError, so callers still see *azure.Error. Resource Graph, Resource Health and the access check stay on
// the azure.Client's own calls. Every new Azure call needs its permission
// in docs/reference/azure-permissions.md and plugin/src/README.md. Model IDs and names are validated before they reach a path or KQL, so a query can't reach
// other ARM paths. History: the range is clamped to Retention (30 days, the source's Retainer value), split into 12 h windows aligned to the
// epoch (6 at a time, each following nextMarker with only {signalName, nextMarker}), windows that ended over 10 min
// ago cached for 6 h, then downsampled. Signal definitions are read in parallel and cached 10 minutes per model. historycache.go: an entity's state history is reused 60 s per model, entity and range (ends rounded to the minute), readers at once sharing one read, so the commitments table and the model rows' objectives don't read it twice.
// signalquery.go (TranslateSignal: a signal as a metric, Log Analytics or Prometheus query, as data, which importing a model as a
// custom model reuses) and signaldata.go (SignalQuerier and SignalDataReader) are the chart per signal
// (docs/contributing/design/signal-charts.md): a Log Analytics signal is replayed (signalreplay.go: its unchanged query once per
// point with `set query_now`, at most 48 points, 4 queries at a time across all charts, singleflight, old points cached, a failed point NaN, a 4xx stops it), a metric is read
// from the metrics API and several series combined exactly (signalmetric.go), and everything else, or either of those
// failing, is the recorded values (getSignalHistory) named "recorded by the health model". signalprom.go: a PromQL
// signal is run by the browser on a Grafana Prometheus datasource on its Azure Monitor workspace (the setting
// prometheusDatasources, else the datasource whose address is the workspace's prometheusQueryEndpoint, read once per 10 min
// with a GET), with the recorded values next to the line; without one, the recorded values and a notice.
package azurehm
