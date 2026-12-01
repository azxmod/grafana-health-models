# Design notes

Notes for maintainers: designs, decisions and how parts work inside. The user pages describe what the plugin does;
these pages say why it works that way and what to keep in mind when you change it. How the parts fit together is in
[architecture.md](../architecture.md).

These pages don't follow every rule of the docs style ([CONTRIBUTING.md](../../../CONTRIBUTING.md#write-the-docs)): they may have long sentences and code paths.

| Page | About |
| --- | --- |
| [packages.md](packages.md) | The backend's package layout, the import rules between layers and where a new feature goes. |
| [custom-health-models.md](custom-health-models.md) | Custom health models: sources, the file format, the evaluator, history, alerts, decisions. |
| [azure-source.md](azure-source.md) | The Azure source: the ARM client, the REST API's facts, the test models. |
| [signal-charts.md](signal-charts.md) | The chart per signal: the signalData query, who runs a signal's query, the Azure translation. |
| [alerting.md](alerting.md) | The alert rules, delivery, Mute, the switches and groups, inside. |
| [teams-card.md](teams-card.md) | The Teams card, the bot, the Workflow link, threads and the watcher. |
| [shared-teams-bot.md](shared-teams-bot.md) | The Teams bot without an Azure Bot: who owns it, which Grafana may post where, and the team's email when its cards don't reach Teams (decided, with the build plan). |
| [chat-platforms.md](chat-platforms.md) | Posting to more chats than Teams, and enriched alerts back to Grafana. |
| [settings-and-ownership.md](settings-and-ownership.md) | Where configuration lives, teams owning models and entities, the pages, who may change what (planned). |
| [diagnostics.md](diagnostics.md) | The Diagnostics page: where its lines come from, who sees what, the landing page cards. |
| [rendering.md](rendering.md) | Drawing the graph images, delivering a card while they are drawn. |
| [model-ownership.md](model-ownership.md) | One owner per model, the teams that claim its entities, watching teams, each team's own settings: the process, the packages, the build stages. |
| [state-layout.md](state-layout.md) | How the state is stored: a document per model, team and card behind one interface, in the plugin's database; the order of writes and edits at the same time. |
| [database.md](database.md) | The plugin's own database (SQLite, PostgreSQL, MySQL): the state changes table, the migrations, the safe start of two instances. |
| [resource-types.md](resource-types.md) | Resource types' names and icons: shipped catalogs (Azure, AWS, GCP) with your changes as a layer on top, a Custom one, YAML download and upload; the icons stay Grafana's. |
| [cross-dashboard-variables.md](cross-dashboard-variables.md) | Trial of Grafana 13.3 cross-dashboard variables: the stored reference, the API, 13.2 behavior, the recommendation. |

Planned work is on the [project board](https://github.com/orgs/azxmod/projects/2).
