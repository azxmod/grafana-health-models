# Choose a health model source

The plugin shows two kinds of health model. One Grafana can show both at once. The views, the alert cards and the
tags work the same for both.

| | Azure Monitor health models | Custom health models |
| --- | --- | --- |
| You build it in | Azure: the portal, Bicep or Terraform | A YAML file in Grafana's models folder |
| Signals come from | What Azure supports: Log Analytics, metrics, Resource Health | Any datasource in Grafana |
| States are worked out by | Azure | The plugin, in Grafana |
| History | Kept by Azure for 30 days | Kept as Grafana annotations |
| Alerts | Azure Monitor alerts, delivered by Grafana | Each change into Degraded or Unhealthy of an entity that defines alerts |
| Acknowledge in Azure, Resource Health, portal links | Yes | No |
| Nested health models | Yes | Not yet |
| Needs Azure | Yes, with read permissions | No |
| Model ID | The model's Azure resource ID | `custom/<name>` |

## Which one to use

Use an **Azure Monitor health model** when:

- your workload runs in Azure and you already build health models there;
- you want Azure's alerts and Resource Health, and to acknowledge alerts in Azure from the card.

Use a **custom health model** when:

- your signals live outside Azure, for example in Prometheus;
- you want the model in Git, next to your code;
- you don't have an Azure Monitor health model, or no access to Azure.

## Next steps

- [Connect Azure](azure.md) to show your Azure Monitor health models.
- [Write a custom model](custom/write-a-model.md).
