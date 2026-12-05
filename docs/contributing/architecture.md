# Architecture

AzX Health Models is one Grafana app plugin with two plugins inside it: a datasource that reads health models, and
a panel that draws them as a graph. The plugin around them installs the dashboards and the alert rules, and turns
alerts into Teams cards. This page is the overview; each part's details are next to its code (see the table).

```mermaid
flowchart LR
  subgraph Sources
    azure[Azure Monitor<br/>health models]
    yaml[Custom models<br/>YAML files]
  end
  subgraph Grafana
    ds[Datasource<br/>pkg/datasource]
    panel[Graph panel<br/>src/panel]
    dash[Dashboards]
    rules[Alert rules]
    app[App plugin<br/>pkg/app]
  end
  teams[Microsoft Teams]
  azure -->|ARM REST API,<br/>Resource Graph| ds
  yaml --> ds
  app -->|evaluates custom models| ds
  ds --> panel --> dash
  ds --> rules -->|webhook| app
  app -->|cards, updates, replies| teams
```

## From a model to a dashboard

1. A model comes from a **source**. Azure Monitor health models are read from the Health Models REST API with the
   datasource's Azure identity (read-only). Custom models are YAML files on Grafana's disk. Their signals are queries
   on any Grafana datasource. The plugin runs those queries on a schedule and keeps every state change in its database. It copies the history of Azure models there too.
2. The **datasource** asks every source for its models and answers Grafana's queries: the graph, an entity's
   details and signals, histories, commitments, alerts. Every source returns the same shapes, so dashboards and
   panels don't know where a model came from.
3. The **dashboards** the plugin installs (one dashboard for a model and its entities) use those queries. The **graph
   panel** draws the model like the Azure portal: cards in their state's color, a timeline view, and a drawer with
   an entity's details and history.

## From an alert to a Teams card

1. The plugin's **alert rules** run the datasource's `firedAlerts` query: one Grafana alert per alert a model has
   fired (Azure's own alerts, or a custom model's entity turning Degraded or Unhealthy).
2. Grafana sends each change to the plugin's **notifier**. The notifier draws the health graph, focused on the
   commitment, itself (`graphlayout`, `graphdraw`) and stores the images.
3. The notifier posts a **card** to each team's Teams channel (the teams subscribed to the entity, else the model's
   owner, set in the model's settings), through the Teams bot or the team's Workflow link.
   Later notifications update the same card and add a line to its thread; a watcher posts what the commitment's
   dependencies did. From the card, people can acknowledge the Azure alert or mute the commitment.
4. For each team with a contact point, an alert rule of the plugin also reads the team's open cards (and the copies it
   follows) and raises one alert per card, labeled `azxmod_enriched="true"`. It reads them with the datasource's
   `openCards` query. The rule sends them to the team's contact point: email, a webhook or any other. Grafana's own Alertmanager takes no posted
   alerts, hence the rule ([chat-platforms.md](design/chat-platforms.md)).

## Where the code is

| Package | What it does |
| --- | --- |
| [`pkg/datasource`](../../plugin/pkg/datasource/doc.go) | The datasource: routes the query types to its views, resources, connection test |
| [`pkg/datasource/graph`](../../plugin/pkg/datasource/graph/doc.go), [`history`](../../plugin/pkg/datasource/history/doc.go), [`signalchart`](../../plugin/pkg/datasource/signalchart/doc.go), [`record`](../../plugin/pkg/datasource/record/doc.go), [`alerts`](../../plugin/pkg/datasource/alerts/doc.go), [`status`](../../plugin/pkg/datasource/status/doc.go) | The datasource's views: the graph and entities, histories and timelines, the signal charts, the recorder's reads, alerts and acknowledging, model status and variables |
| [`pkg/datasource/core`](../../plugin/pkg/datasource/core/doc.go), [`appdata`](../../plugin/pkg/datasource/appdata/doc.go) | What the views share (the query model, the sources' optional features, frame helpers), and what they read from the app plugin |
| [`pkg/engine/healthmodels`](../../plugin/pkg/engine/healthmodels/doc.go) | The model every source returns, the `Source` interface |
| [`pkg/engine/directory`](../../plugin/pkg/engine/directory/doc.go) | Microsoft Graph for Entra ID groups: the token (managed identity, federated app, secret, certificate) and the client that reads a group's users |
| [`pkg/engine/settingsfile`](../../plugin/pkg/engine/settingsfile/doc.go) | The settings file: the YAML format, its parser and JSON Schema, and the resolver of names to models and teams |
| [`pkg/engine/healthmodels/resourcetypes`](../../plugin/pkg/engine/healthmodels/resourcetypes/doc.go) | Resource type names and icons: the shipped catalogs, your changes on top and `Lookup` |
| [`pkg/engine/healthmodels/maintenance`](../../plugin/pkg/engine/healthmodels/maintenance/doc.go) | Maintenance windows: their targets, what they cover, repeat rules and occurrences |
| [`pkg/engine/healthmodels/states`](../../plugin/pkg/engine/healthmodels/states/doc.go) | Roll-ups, health objectives, downsampling, the alerts health states raise |
| [`pkg/engine/sources/azure`](../../plugin/pkg/engine/sources/azure/doc.go), [`pkg/engine/azure`](../../plugin/pkg/engine/azure/doc.go), [`pkg/engine/azure/alerts`](../../plugin/pkg/engine/azure/alerts/doc.go) | Azure Monitor health models, the Azure client, and Azure Monitor alerts |
| [`pkg/engine/sources/custom`](../../plugin/pkg/engine/sources/custom/doc.go), [`format`](../../plugin/pkg/engine/sources/custom/format/doc.go), [`evaluator`](../../plugin/pkg/engine/sources/custom/evaluator/doc.go) | Custom models: the source, the YAML format, the evaluator |
| [`pkg/app`](../../plugin/pkg/app/doc.go) | The plugin: wiring and the resources of the operations, models and teams, the Diagnostics lines |
| [`pkg/platform/operations`](../../plugin/pkg/platform/operations/doc.go) | The stored operations: the model, team and catalog documents, the store, the write order, the revision check of a save |
| [`pkg/platform/changes`](../../plugin/pkg/platform/changes/doc.go) | The rules of a change to a team or a model, as functions of plain data (what to set, the document now, who acts): the handlers of the models and teams and anything else that changes the operations call them |
| [`pkg/features/models`](../../plugin/pkg/features/models/doc.go), [`catalogs`](../../plugin/pkg/features/catalogs/doc.go), [`tenants`](../../plugin/pkg/features/tenants/doc.go) | The resources of a model's settings and ownership, with the pruning of gone models; the resource type catalogs; the names of tenants and a card's tenant |
| [`pkg/features/teamsettings`](../../plugin/pkg/features/teamsettings/doc.go) | The teams' resources: the list, a team's settings and the models it follows, the test card, who may acknowledge, the pruning of deleted Grafana teams |
| [`pkg/features/groupsync`](../../plugin/pkg/features/groupsync/doc.go) | Makes a Grafana team's members the users of its Entra ID group, and keeps its admins while the tenant has them |
| [`pkg/features/settingsfile`](../../plugin/pkg/features/settingsfile/doc.go) | Applies the settings files through the pages' rules and keeps what they manage locked |
| [`pkg/features/custommodels`](../../plugin/pkg/features/custommodels/doc.go) | The custom models API: custom models kept in the plugin's database, by name, for Terraform and scripts |
| [`pkg/features/settingsapi`](../../plugin/pkg/features/settingsapi/doc.go) | The settings API: teams' and models' settings by name for Terraform and scripts, with an OpenAPI description |
| [`pkg/features/diagnostics`](../../plugin/pkg/features/diagnostics/doc.go) | The Diagnostics lines, the Configuration page's checks (secrets, bot sign-in, email, database) and the images' stats |
| [`pkg/platform/settings`](../../plugin/pkg/platform/settings/doc.go), [`dbsetup`](../../plugin/pkg/platform/dbsetup/doc.go) | The app's settings read from jsonData and secureJsonData; the plugin's own database, opened in the background |
| [`pkg/platform/routes`](../../plugin/pkg/platform/routes/routes.go) | `routes.Wrap`: the reads and writes middleware that `pkg/app` hands each feature's `Routes(mux, wrap)` |
| [`pkg/platform/namesread`](../../plugin/pkg/platform/namesread/namesread.go) | Reads the models, teams and entities a name is resolved against, for the settings file and the settings API |
| [`pkg/platform/tagread`](../../plugin/pkg/platform/tagread/tagread.go) | Reads the Teams tags and Slack user groups a team can mention, for the Mentions box and the tag names of the settings file and API |
| [`pkg/platform/reply`](../../plugin/pkg/platform/reply/doc.go), [`audit`](../../plugin/pkg/platform/audit/doc.go) | The JSON replies and the refusals of a save (the 409); who changed what and the team names |
| [`pkg/features/customeval`](../../plugin/pkg/features/customeval/doc.go) | The custom models' evaluator in the app, its store and the resources the datasource reads |
| [`pkg/features/teammembers`](../../plugin/pkg/features/teammembers/doc.go) | A team's members and, for a team synced from an Entra ID group, its last sync, for the team's Members box |
| [`pkg/features/notifyinbox`](../../plugin/pkg/features/notifyinbox/doc.go) | The alert notifications a Grafana replica without the plugin's state stores in the database, and the holder's drain of them |
| [`pkg/features/promsources`](../../plugin/pkg/features/promsources/doc.go) | The Prometheus datasources of Grafana (UID, name, address), for the datasource to find the one on an Azure Monitor workspace |
| [`pkg/features/settled`](../../plugin/pkg/features/settled/doc.go) | The store of settled reads: what a source returned for a time that has ended, kept so it's not asked for again |
| [`pkg/features/devseed`](../../plugin/pkg/features/devseed/doc.go) | The development seed: past data for `tools/seed -fast`, written through the stores and taken back by tag |
| [`pkg/engine/ownership`](../../plugin/pkg/engine/ownership/doc.go) | The owner per model, the teams that act on or follow it (kinds `assigned` and `following`), the rules, who gets a card (`Route`) |
| [`pkg/platform/access`](../../plugin/pkg/platform/access/doc.go) | Who may do what: Grafana's org roles, teams and team admins |
| [`pkg/engine/state`](../../plugin/pkg/engine/state/doc.go) | The state: documents with revisions behind a storage interface, a folder of files as the back end, one active writer, its version |
| [`pkg/features/install`](../../plugin/pkg/features/install/doc.go) | Installs the dashboards, library panels and alert rules |
| [`pkg/engine/notify`](../../plugin/pkg/engine/notify/doc.go) | Alerts to cards: posting, updates, threads, the watcher, what mutes and windows hold back |
| [`notify/records`](../../plugin/pkg/engine/notify/records/doc.go) | The records in the state: posted cards, intents, mutes, maintenance windows, held notifications, deliveries; the write order a stop recovers from |
| [`notify/images`](../../plugin/pkg/engine/notify/images/doc.go) | The graph images of a card: reading the graph, drawing, upload to the images storage, the links signed again from the records' blob names |
| [`healthmodels/graphlayout`](../../plugin/pkg/engine/healthmodels/graphlayout/doc.go) | The one layout of the graph (cards, routed links, line jumps), for the graph panel and the images, and the image's frame |
| [`notify/graphdraw`](../../plugin/pkg/engine/notify/graphdraw/doc.go) | Draws a graph as a PNG: cards, links, icons, fonts, the dark and light palettes |
| [`features/mute`](../../plugin/pkg/features/mute/doc.go), [`features/resolve`](../../plugin/pkg/features/resolve/doc.go), [`features/maintenance`](../../plugin/pkg/features/maintenance/doc.go) | Mute, Resolve (closing a card left open) and the maintenance windows: their resources and watcher steps, which windows cover what |
| [`pkg/engine/notify/card`](../../plugin/pkg/engine/notify/card/doc.go) | What a card says, and the Teams Adaptive Card and Slack Block Kit renderers |
| [`pkg/engine/channels/teams`](../../plugin/pkg/engine/channels/teams/doc.go) | The Teams bot and Workflow link |
| [`pkg/engine/channels/slack`](../../plugin/pkg/engine/channels/slack/doc.go) | The Slack channel: a Slack app's bot, Block Kit cards, the image upload, user group mentions |
| [`pkg/engine/channels/email`](../../plugin/pkg/engine/channels/email/doc.go) | The email channel: SMTP, threads, the image inline |
| [`pkg/platform/grafana`](../../plugin/pkg/platform/grafana/doc.go) | Grafana's API as the plugin's service account |
| [`pkg/platform/dsroute`](../../plugin/pkg/platform/dsroute/doc.go) | The datasources of the type: the union of their model lists and each model's owning datasource |
| [`pkg/features/install/dashboards`](../../plugin/pkg/features/install/dashboards/embed.go) | The generated dashboards and library panels, embedded |
| [`pkg/platform/seal`](../../plugin/pkg/platform/seal/doc.go) | Encrypts the secrets in the state (the teams' Workflow links) with the plugin's state encryption key |
| [`pkg/engine/ids`](../../plugin/pkg/engine/ids/doc.go) | The IDs of the plugin's objects in Grafana that several packages name |
| [`pkg/engine/rendering`](../../plugin/pkg/engine/rendering/doc.go) | The Draw images setting and the log and metrics of the images drawn |
| [`tools/`](../../plugin/tools/card/main.go) | Go programs for testing: post a test card (`card`). They import the packages above; `pkg/engine/notify/card/cardtest` builds the test notification |
| [`src/datasource`](../../plugin/src/datasource/module.ts) | The datasource's query and config editors |
| [`src/panel`](../../plugin/src/panel/module.ts) | The graph panel, its timeline view and the entity drawer |
| [`src/pages`](../../plugin/src/pages/App.tsx), [`src/components/AppConfig`](../../plugin/src/components/AppConfig/AppConfig.tsx) | The plugin's pages and its Configuration page |
| [`plugin/dashboards/main.go`](../../plugin/dashboards/main.go) | Generates the dashboards and library panels |

Which package may use which (an arrow is an import; `pkg/` omitted where the box says so): The layers and their rules: [packages](design/packages.md).

```mermaid
flowchart TD
  app[pkg/app] --> install[features/install] & notify[pkg/engine/notify] & teams[channels/teams] & grafana[platform/grafana]
  app --> mute[features/mute] & resolve[features/resolve] & maintenance[features/maintenance]
  mute & resolve & maintenance --> notify
  maintenance --> grafana
  notify --> records[notify/records] & images[notify/images]
  images --> records
  app & notify & records --> state[engine/state]
  app --> ownership[engine/ownership] & access[platform/access]
  notify --> ownership
  access --> grafana
  app --> custom[sources/custom] & evaluator[custom/evaluator] & rendering[engine/rendering]
  install --> dashboards[install/dashboards]
  install & notify --> grafana
  notify & teams & records --> card[notify/card]
  notify --> rendering
  grafana --> rendering
  install & notify & card & grafana --> ids[engine/ids]
  app --> card & ids
  maintenance --> custom
  card --> healthmodels[pkg/engine/healthmodels]
  app --> healthmodels
  ds[pkg/datasource] --> views[datasource/graph, history,<br/>alerts, status]
  ds & views --> core[datasource/core] --> appdata[datasource/appdata]
  ds --> azuresrc[sources/azure] & custom & azure
  appdata --> custom
  views & core --> states[healthmodels/states]
  azuresrc --> azure[pkg/engine/azure] & alerts[azure/alerts]
  alerts --> azure
  evaluator --> custom --> format[custom/format]
  custom & evaluator --> states
  states & format & azuresrc & views & core --> healthmodels
```

More: [sources](../health-models/choose-a-source.md), [notifications](../notifications/how-it-works.md), [graph images](../notifications/graph-images.md).
