# AzX Health Models documentation

These docs cover AzX Health Models: how to try it, install it, show health models and get their alerts as cards. This
page is an index; each section is a folder with its own index.

## Sections

- **[get-started/](get-started/README.md)**: try the plugin on your machine and learn the concepts
- **[install/](install/README.md)**: install the plugin on your Grafana or deploy Grafana with it in Azure
- **[health-models/](health-models/README.md)**: show Azure Monitor health models or write custom ones
- **[monitor/](monitor/README.md)**: the app pages, the graph, the entity and the dashboards
- **[alerts/](alerts/README.md)**: the alert timeline, mutes, acknowledgements and maintenance windows
- **[notifications/](notifications/README.md)**: cards in Microsoft Teams, Slack, email and contact points
- **[administration/](administration/README.md)**: the plugin's settings, settings as code, tenants and Diagnostics
- **[reference/](reference/README.md)**: every setting, field, endpoint, permission and limit
- **[contributing/](contributing/README.md)**: how the plugin is built and released

## Writing

Every page follows the [Microsoft Writing Style Guide](https://learn.microsoft.com/style-guide/welcome/), with US
spelling: write to the reader, active voice, present tense, short sentences, one term for one thing. Apply it to each
new page and to each sentence you change in an existing one. `scripts/dev/check.sh` checks the style with Vale.

The pages are organized by [Diátaxis](https://diataxis.fr/): `get-started/` is the tutorial; `install/`,
`health-models/`, `monitor/`, `alerts/`, `notifications/` and `administration/` are how-to; `reference/` is reference;
`get-started/concepts.md` and `contributing/` are explanation. Decide which kind a page is before you write it, and
keep steps, facts and reasons in their own pages.

## Repository layout

```
grafana-health-models/
├── plugin/       # The product: the app plugin with its datasource and panel, and the dashboards' generator
├── docs/         # The documentation (you are here)
├── stack/        # The local stack: Grafana's settings, sample models and a simulated web shop
├── examples/     # Terraform for Grafana with the plugin in Azure, and its Docker image
├── scripts/      # Scripts to develop, test and release
├── teams-app/    # The Microsoft Teams app package and its runbook
└── slack-app/    # The Slack app manifest and its runbook
```
