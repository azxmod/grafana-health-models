# Package layout

The backend's Go packages (`plugin/pkg`) sit in layers, so new code has a known place and old packages aren't reshaped
after each feature. `plugin/pkg/layering` fails the tests when an import goes the wrong way.

## The layout

```
pkg/
  engine/         what a server without Grafana would share (see below)
    healthmodels/ domain: model types, states, maintenance windows, resource types, the graph layout, the Source interface
    frames/       the query answer's frames
    ids/          model, entity and card IDs
    db/ state/    the plugin's database; documents with revisions and the lock
    ownership/ rendering/  owners, subscriptions, `Route`; the image log and metrics
    settingsfile/ the settings files' format and what they mean (a Plan)
    directory/    Microsoft Graph: the token (managed identity, federated, secret, certificate) and the group members client; graphfake
    notify/       the notifier: records, graph, graphdraw, images, card
    channels/     teams (connector, teamsfake), email
    sources/      azure, custom: one package per model source
    azure/        the Azure clients
  platform/       what the Grafana plugin's features stand on: grafana, dsroute, settings, seal, access, audit, changes,
                  dbsetup, reply, operations, routes, sdklog
  datasource/     one package per query family, plus core
  grafanaurl/     the address the plugin calls Grafana at (the app and the datasource both read it)
  features/       models, teamsettings, catalogs, tenants, diagnostics, maintenance, mute, resolve, mentions, timeline, settingsfile, groupsync, teammembers, customeval, devseed, recorder, notifyinbox, promsources, settled, install
  app/            wiring only: builds the parts and registers each feature's resources
  cmd/            app, datasource, fakechat
```

## Why the engine exists

The engine is everything that reads health models, keeps state, decides who is told and draws the card, with no
Grafana client and no plugin runtime. A future server that runs without Grafana shares it unchanged; the Grafana
plugin is one host of it. The engine imports neither the plugin SDK nor `grafana-azure-sdk-go` (other `github.com/grafana/` libraries that work
without Grafana are fine). What it needs from Grafana comes in through small interfaces and options: `graph.Querier`,
`notify.Options.FiringNow` and `BaseURL`, `notify.WithExternalURL` (Grafana's address, set by the app on each request),
`azure.Signer` (the sign-in, made from the datasource's settings by `pkg/datasource/azureauth`). It logs with `log/slog`,
which `pkg/platform/sdklog` sends to the SDK's logger; Azure's failures are `azure.RemoteError`, which the datasource
answers as downstream errors. The role checks of its HTTP resources are the plugin's (`pkg/platform/access`, `pkg/app`).

## The rules

Imports go one way, lowest layer first:

`engine` ← `platform` ← `features` ← `app` (← `cmd`); `datasource` stands apart.

Inside the engine, lowest first:

`healthmodels`, `frames`, `ids` ← `db`, `state`, `ownership`, `rendering` ← `notify` ← `channels`; `sources` and
`azure` stand apart.

- A package imports its own layer or a lower one, never a higher one.
- A feature never imports another feature. What two features share moves down, to `platform` or into the engine,
  where it belongs. Test helper packages (names ending in `test`) are exempt.
- The engine imports nothing outside itself.
- `engine/sources`, `engine/azure` import no notifier, channel, platform or feature code; `datasource` and
  `grafanaurl` import the engine's `healthmodels`, `sources` and `azure`, never `platform`, `features`, `app`: the
  datasource runs in its own process and reads the app over HTTP (`datasource/appdata`).
- Azure-only code lives in `engine/sources/azure` or `engine/azure`, never in the shared layers.

`pkg/layering/layering_test.go` checks all of it with `go list -json`, test imports included. An exception is listed
there with its reason and a TODO; the test also fails when a listed exception is no longer needed.

## Where a new feature goes

A folder under `features/<name>/` with:

| File | Holds |
| --- | --- |
| `doc.go` | What it owns, where to start, what it must not import, its invariants |
| `types.go` | Its types |
| `store.go` | What it reads and writes in the state |
| `resource.go` | Its resources (the HTTP handlers) and their dependencies as a struct; `routes.go`: `Routes(mux, wrap)` mounts them |
| `*_test.go` | Tests in the style of its neighbors |

Then one registration line in `pkg/app` (`app.go` builds the dependencies and hands them to the feature's API). No
logic goes into `pkg/app`.

A feature that has to run in the notifier (a watcher step, a hook) is plugged in through the engine's hooks, as Mute,
Resolve and Maintenance are; the engine doesn't import it.

## Size

A guide for the builder and reviewer agents, not a check: about 8 non-test files per package and about 300 lines per
file. A package is split by topic when a feature touches it and it is too big.

## What sits where, and why

| Package | Layer | Why |
| --- | --- | --- |
| `operations`, `reply` | platform | Every feature reads the stored operations; the replies are the shared HTTP answers |
| `routes` | platform | `routes.Wrap` is the reads and writes middleware a feature's `Routes(mux, wrap)` mounts its handlers with; features can not import `pkg/app`, which makes it |
| `changes` | platform | The rules of a change to a team, a model, a catalog or a tenant (the apply functions) are called by the page handlers of their features and by whatever else changes the operations without a request; a feature can not import another, so they sit below both |
| `ownership`, `rendering`, `db`, `state`, `ids`, `frames` | engine | The notifier reads the owners, the state and the image log; none needs Grafana |
| `grafana`, `settings` | platform | Grafana's API as the service account, the settings read from `jsonData` |
| `grafanaurl` | beside `datasource` | Both processes use it; it imports nothing |
| `graphlayout` | engine/healthmodels | The graph panel (through the datasource) and the images draw from the same layout, so it sits below both |
| `card`, `records`, `graph`, `graphdraw`, `images`, `notifytest` | engine/notify | The notifier's own parts |
| `install/dashboards` | features/install | The embedded JSON `plugin/dashboards/main.go` generates |
| `ids.IsCardContactPoint`, `ownership.SameRow`, `operations.RowOf`, `db.RecorderFailure` | engine, platform | Moved down from `install`, `models` and `recorder`, which other features used |
