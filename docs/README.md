# AzX Health Models

AzX Health Models shows health models in Grafana. A health model describes your workload as entities, such as a
checkout flow, an API or a database. Each entity has a health state, and states roll up from children to parents.
You see the model as a graph, follow its history over time and get an alert card in Microsoft Teams when a
commitment turns unhealthy.

The plugin works with two kinds of health model:

- **Azure Monitor health models**, which you build in Azure. The plugin reads them from Azure.
- **Custom health models**, which you write as YAML files. Their signals query any datasource in Grafana.

## Who it's for

- **Operators and on-call engineers** read the graph, the timeline and the alert cards.
- **Service owners** describe their service as a health model and set its health objectives.
- **Grafana admins** install the plugin, connect Azure and set up the alert cards.

## Where to start

| You want to                                     | Read                                                   |
| ----------------------------------------------- | ------------------------------------------------------ |
| Try it on your machine                          | [Get started](getting-started.md)                      |
| Learn the words: entity, signal, health rollup  | [Concepts](concepts.md)                                |
| Read the graph, the timeline and the entity view | [Views](views.md)                                      |
| Choose between Azure and custom models          | [Health models](health-models/README.md)               |
| Show your Azure Monitor health models           | [Azure Monitor health models](health-models/azure.md)  |
| Write your own model in YAML                    | [Custom health models](health-models/custom/README.md) |
| Get notifications in Teams                      | [Notifications](notifications/README.md)               |
| See what AzX Health Models finds wrong          | [Diagnostics](diagnostics.md)                          |
| Hold back alerts during planned work            | [Schedule maintenance](notifications/maintenance.md)   |
| See what happened to an alert                   | [Alert timeline](notifications/alert-timeline.md)      |
| Add the plugin to a Grafana you run             | [Install on your own Grafana](hosting/install.md)      |
| Run Grafana with the plugin in Azure            | [Hosting](hosting/README.md)                           |
| Give the Azure identity its permissions         | [Azure permissions](permissions.md)                    |
| Look up a setting of the plugin                 | [Settings reference](settings.md)                      |
| Keep teams' and models' settings as code        | [Settings as code](settings-file.md)                   |
| Sync a team's members from an Entra ID group    | [Entra ID groups](hosting/entra-groups.md)             |
| Set teams' and models' settings from Terraform or a script | [Settings API](settings-api.md)                          |
| Keep custom models in Grafana and manage them from Terraform or a script | [Custom models API](custom-models-api.md) |

## More

- [How it's built](architecture.md): the parts of the plugin, for developers.
- [Design notes](design/README.md): decisions and designs, for maintainers.
- [Release](release.md): cut a release and install it, for maintainers.
- [Roadmap](https://github.com/orgs/azxmod/projects/2): what comes next, on GitHub.
- [Scripts](../scripts/README.md): the helper scripts for development, tests and Azure.
