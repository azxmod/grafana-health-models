# AzX Health Models

Health models for Grafana: see your workload as a graph of entities whose health rolls up to what your users depend
on, follow each entity's history, and get an alert card in your team's channel when a commitment fails.

> [!NOTE]
> **Project status: active development.** AzX Health Models runs in production and monitors real workloads. Each
> release follows the feedback of the teams that use it, so features and settings can still change between minor
> versions. The [changelog](CHANGELOG.md) lists every change.

![The Health model dashboard: a web shop's health model as a graph, Checkout unhealthy, and every entity's timeline under it](plugin/src/img/screenshots/dashboard.jpg)

AzX Health Models is a Grafana app plugin. It reads [Azure Monitor health models](https://learn.microsoft.com/azure/azure-monitor/health-models/overview)
from Azure, and it runs custom health models that you write as YAML files, with signals on any datasource in your
Grafana. Both look and alert the same way.

## What you get

### The graph and the history of every entity

Each model opens as a graph: the root at the top, the commitments below it, each entity in its health state. Pick an
entity to see its timeline, its signals and its incidents.

![A model's page: the graph with Checkout picked, and Checkout's signals and dependencies over the last 24 hours](plugin/src/img/screenshots/model-graph.jpg)

### Commitments at a glance

The **Commitments** page lists every model with a commitment, the worst state first, with a 24-hour strip of its
state and the team that owns it.

![The Commitments page: one row per model with its state, its 24-hour strip and its owner](plugin/src/img/screenshots/commitments.jpg)

### Alert cards where your team works

When a commitment turns Degraded or Unhealthy, the owner team gets one card in Microsoft Teams, Slack or email, with
the cause and an image of the graph. The card updates in place until it recovers, and its thread tells each change.

![An alert card in a Microsoft Teams channel with the cause, the graph image and the buttons](plugin/src/img/screenshots/teams-card.jpg)

### Every alert from fired to closed

Each alert has a drawer with its timeline: what fired, which teams got the card, who muted, acknowledged or resolved
it. Mute or resolve it there for every team at once.

![An alert's drawer with the Handle box and the timeline of the alert](plugin/src/img/screenshots/alerts.jpg)

### Teams, owners and maintenance windows

Each model has an owner team. Other teams act on single entities or follow a model as read-only copies. Maintenance
windows hold back the cards of planned work.

## Try it

Run Grafana with the plugin and two sample models in Docker, in about 10 minutes, with no Azure account:
[Try AzX Health Models](docs/get-started/quickstart.md).

## Install on your Grafana

Add the plugin to a Grafana you run, or deploy Grafana with it in Azure:
[Install on your own Grafana](docs/install/your-own-grafana.md).

## Documentation

- **[Get started](docs/get-started/README.md)**: try it and learn the concepts
- **[Install](docs/install/README.md)**: your own Grafana, Azure Container Apps, Azure App Service, replicas, backups
- **[Health models](docs/health-models/README.md)**: Azure Monitor health models and custom health models in YAML
- **[Monitor](docs/monitor/README.md)**: the app pages, the graph, the entity and the dashboards
- **[Alerts](docs/alerts/README.md)**: timelines, mutes, acknowledgements and maintenance windows
- **[Notifications](docs/notifications/README.md)**: Microsoft Teams, Slack, email and contact points
- **[Administration](docs/administration/README.md)**: settings, settings as code, Entra ID groups, Diagnostics
- **[Reference](docs/reference/README.md)**: settings, model fields, APIs, permissions and limits
- **[Contributing](CONTRIBUTING.md)**: build the plugin, run the local stack and test a change

## Requirements

- Grafana 13.3 or later, with a single organization
- A database for the plugin's data: SQLite, PostgreSQL or MySQL
- For Azure Monitor health models: an Azure identity with read access to the models
- For alert cards (optional): a Microsoft Teams bot or Workflow link, a Slack app, an SMTP server or a Grafana contact
  point

## License

AzX Health Models is licensed under the [Apache License 2.0](LICENSE). Third-party code it uses is listed in
[THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md).
