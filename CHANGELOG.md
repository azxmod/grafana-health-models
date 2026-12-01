# Changelog

All notable changes to AzX Health Models. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the versions follow [Semantic Versioning](https://semver.org/). A release's notes are its section here.

## [Unreleased]

## [1.2.3] - 2026-12-01

The first public version. AzX Health Models shows health models in Grafana, from Azure Monitor or from YAML files, and tells the team that owns a model when a commitment turns unhealthy.

### Added

- **Health models from two sources.** Azure Monitor health models are read from the Health Models REST API, with their entities, relationships, states and history. Custom health models are YAML files whose signals query any Grafana datasource, evaluated by the plugin; the files can also be kept in the plugin's database and managed through an API. A custom entity can nest a model of either source. [Health models](docs/health-models/choose-a-source.md)
- **The health graph.** A panel that draws a model as cards and links, with each entity's state and failing signals, nested models opened along the failing path, a search, zoom and a quick-look drawer. The same layout draws the images in alert cards. [Views](docs/monitor/app-pages.md)
- **History.** A timeline of every entity's state over time, a daily status view, signal charts and the history of a signal, kept in the plugin's database so a range that has settled is not asked for again.
- **Commitments and health objectives.** A commitment is an entity with a health objective. The Commitments page lists the models that have one, with its state, a 24-hour strip and its alerts.
- **Alerts and cards.** When a commitment turns Degraded or Unhealthy, the owning team gets a card in its Microsoft Teams channel (through a bot or a Workflow link), a Slack message, an email, or a message through any Grafana contact point. A card carries the graph image, is updated in place and replies in its thread as the state changes. [Notifications](docs/notifications/how-it-works.md)
- **Owners, teams and subscriptions.** Grafana teams own models, act on single entities or follow a model read-only. A team's members can sync from an Entra ID group. Settings are kept in the plugin's state, or as code in a settings file or through the settings API. [Owners](docs/notifications/owners.md), [Settings as code](docs/administration/settings-file.md)
- **Mute, resolve, acknowledge and maintenance windows.** Hold back notifications for planned work, mute an alert, resolve one manually, and acknowledge an Azure alert from its card. Every alert has a timeline of what happened to it. [Mute and acknowledge](docs/alerts/mute-acknowledge-resolve.md), [Maintenance](docs/alerts/maintenance.md)
- **Dashboards and library panels.** A Health model dashboard, with pickers for the model and the team's view, and library panels for the graph, the timeline and the daily status.
- **Diagnostics.** A page that lists what the plugin finds wrong or odd: models it can't read, entities that flap, cards that never reached a channel, the state of its database. [Diagnostics](docs/administration/diagnostics.md)
- **Hosting examples.** Terraform for Grafana with the plugin on Azure Container Apps or Azure App Service, with a database, a Key Vault for the secrets and the managed identity that reads the models, and a Docker image published with each release. [Hosting](docs/install/plan-a-deployment.md)
