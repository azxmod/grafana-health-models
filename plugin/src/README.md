# AzX Health Models

AzX Health Models shows health models in Grafana: the health graph, the history of entities and signals, and
commitments. When a commitment turns Degraded or Unhealthy, the plugin notifies the team that owns it: a card in its
Microsoft Teams channel, or a message through any Grafana contact point.

![The Health model dashboard: a health model as a graph with every entity's timeline under it](https://raw.githubusercontent.com/azxmod/grafana-health-models/main/plugin/src/img/screenshots/dashboard.jpg)

A health model can come from two sources:

- **Custom health models**: YAML files, with signals as queries on any Grafana datasource.
- **Azure Monitor health models**: read from Azure.

The app plugin contains the **AzX Health Models datasource** and the **AzX Health Graph** panel, each a
nested plugin. Open it in the menu under **Observability** > **AzX Health Models**; **Diagnostics** there lists what the plugin finds wrong or odd and the cards still open in a channel.

## Requirements

- Grafana 13.3 or later, with a single organization.
- Somewhere to send notifications (optional): a Teams bot, a Teams Workflow link, or a Grafana contact point.

## Set it up

The detail for each step is on the page linked in it, in the [documentation](https://github.com/azxmod/grafana-health-models/tree/main/docs).

1. **Let the plugin manage its service account** (`externalServiceAccounts` and `managed_service_accounts_enabled` in
   Grafana's configuration), and give it a database for its state (SQLite or a server). See
   [Prepare Grafana](https://github.com/azxmod/grafana-health-models/blob/main/docs/install/your-own-grafana.md#prepare-grafana).
2. **Add your health models.** Custom health models: put the YAML files in a folder (below). Azure Monitor health
   models: give the datasource an identity that can read them. See
   [Health models](https://github.com/azxmod/grafana-health-models/blob/main/docs/health-models/README.md).
3. **Choose how notifications go out** on the plugin's page (**Configuration**): the **Teams**, **Email** and **Slack** tabs. See
   [docs/notifications/](https://github.com/azxmod/grafana-health-models/blob/main/docs/notifications/how-it-works.md).
4. **Create Grafana teams and give each a destination** on **Settings** > **Teams**: a Teams channel, a Workflow
   link or a contact point. See
   [docs/notifications/owners.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/notifications/owners.md).
5. **Give each model an owner** on **Models**: choose **No owner** under **Team**, open the model, and on its **Settings**
   tab choose the team under **Owner**. The owner's team admins can also add teams that act on or follow single entities.
6. **Check Post alert cards** in the model's settings. It's on for every model; a model with it off is silent.

## Custom health models

A custom health model is one YAML file, with signals as queries on Grafana datasources. Set the folder in both sections
of Grafana's configuration. Grafana loads the files within about 10 seconds of a change:

```ini
[plugin.azxmod-healthmodels-datasource]
custom_models_dir = /etc/grafana/custom-models

[plugin.azxmod-healthmodels-app]
custom_models_dir = /etc/grafana/custom-models
```

Or keep the models in the plugin's database and manage them from Terraform or a script, with the
[custom models API](https://github.com/azxmod/grafana-health-models/blob/main/docs/reference/custom-models-api.md).

## More

![An alert card in a Microsoft Teams channel with the cause, the graph image and the buttons](https://raw.githubusercontent.com/azxmod/grafana-health-models/main/plugin/src/img/screenshots/teams-card.jpg)

| Topic                                            | Page                                                                                                                                  |
| ------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------- |
| Try it on your machine                           | [get-started/quickstart.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/get-started/quickstart.md)                 |
| The app pages, the graph and the dashboards      | [monitor/README.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/monitor/README.md)                                 |
| Custom health models                             | [health-models/custom/README.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/health-models/custom/README.md)       |
| Azure Monitor health models                      | [health-models/azure.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/health-models/azure.md)                       |
| Teams and owners                                 | [notifications/owners.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/notifications/owners.md)                     |
| Microsoft Teams, Slack, email and contact points | [notifications/README.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/notifications/README.md)                     |
| Mute, resolve and maintenance windows            | [alerts/README.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/alerts/README.md)                                   |
| Configure the plugin                             | [administration/plugin-settings.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/administration/plugin-settings.md) |
| Every setting                                    | [reference/settings.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/reference/settings.md)                         |
| Azure permissions                                | [reference/azure-permissions.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/reference/azure-permissions.md)       |
| Hosting examples                                 | [install/plan-a-deployment.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/install/plan-a-deployment.md)           |
