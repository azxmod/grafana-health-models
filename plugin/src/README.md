# AzX Health Models

AzX Health Models shows health models in Grafana: the health graph, the history of entities and signals, and
commitments. When a commitment turns Degraded or Unhealthy, the plugin notifies the team that owns it: a card in its
Microsoft Teams channel, or a message through any Grafana contact point.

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
   [docs/settings.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/settings.md).
2. **Add your health models.** Custom health models: put the YAML files in a folder (below). Azure Monitor health
   models: give the datasource an identity that can read them. See
   [docs/health-models/](https://github.com/azxmod/grafana-health-models/blob/main/docs/health-models/README.md).
3. **Choose how notifications go out** on the plugin's page (**Configuration**): the **Teams**, **Email** and **Slack** tabs. See
   [docs/notifications/](https://github.com/azxmod/grafana-health-models/blob/main/docs/notifications/README.md).
4. **Create Grafana teams and give each a destination** on **Settings** > **Teams**: a Teams channel, a Workflow
   link or a contact point. See
   [docs/notifications/owners.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/notifications/owners.md).
5. **Give each model an owner** on **Models**: choose **No owner** under **Team**, open the model, and on its **Settings**
   tab choose the team under **Owner**. The owner's team admins can also add teams that act on or follow single entities.
6. **Check Post alert cards** in the model's settings. It is on for every model; a model with it off is silent.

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
[custom models API](https://github.com/azxmod/grafana-health-models/blob/main/docs/custom-models-api.md).

## More

| Topic                                    | Page                                                                                                                                               |
| ---------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| Get started on your machine              | [docs/getting-started.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/getting-started.md)                                       |
| Pages, views and the entity details      | [docs/views.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/views.md)                                                           |
| Custom health models                     | [docs/health-models/custom/README.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/health-models/custom/README.md)               |
| Azure Monitor health models              | [docs/health-models/azure.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/health-models/azure.md)                               |
| Teams, owners, subscriptions             | [docs/notifications/owners.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/notifications/owners.md)                             |
| Microsoft Teams cards, mentions, Resolve | [docs/notifications/ms-teams.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/notifications/ms-teams.md)                         |
| Slack cards                              | [docs/notifications/slack.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/notifications/slack.md)                               |
| Email from the plugin                    | [docs/notifications/email.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/notifications/email.md)                               |
| Other contact points                     | [docs/notifications/other-channels.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/notifications/other-channels.md)             |
| Mute and acknowledge                     | [docs/notifications/mute-and-acknowledge.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/notifications/mute-and-acknowledge.md) |
| Maintenance windows                      | [docs/notifications/maintenance.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/notifications/maintenance.md)                   |
| Graph images                             | [docs/hosting/rendering.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/hosting/rendering.md)                                   |
| Every setting                            | [docs/settings.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/settings.md)                                                     |
| Permissions for each source              | [docs/permissions.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/permissions.md)                                               |
| Hosting examples                         | [docs/hosting/README.md](https://github.com/azxmod/grafana-health-models/blob/main/docs/hosting/README.md)                                         |
