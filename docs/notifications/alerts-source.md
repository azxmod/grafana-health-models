# Choose the alerts source

The alerts source says who raises the alerts of a health model: Azure Monitor, or AzX Health Models. Which entities
alert is the same in both: each entity defines its own alerts, with a severity for Degraded and for Unhealthy. An
entity without alerts never alerts.

| Source | Where an entity defines its alerts | What is delivered | Which models |
| --- | --- | --- | --- |
| **Azure alerts** | In Azure, in the entity's alert configuration. Azure raises the alert and the plugin reads it through Resource Graph. | Every alert Azure fires. | Azure Monitor health models. This is the default. |
| **Grafana alerts** | The same place: the plugin takes each entity's alert configuration from Azure, or from the `alerts:` of the entity in a custom model's file. The plugin raises the alert when the entity is in a state it has an alert for. | The alerts of the entities that define them, with the severity each sets. | Azure Monitor health models you switch to it, and every custom health model. |

Custom health models always use Grafana alerts. They have no setting. Their entities define alerts in the file: see
[Alerts](../health-models/custom/write-a-model.md#alerts).

## What changes with Grafana alerts

You gain:

- The same entities alert as with Azure alerts, with the same severities. Only who raises the alert changes.
- The alert comes about a minute earlier, because it doesn't wait for Resource Graph to list Azure's alert.

You lose:

- **Acknowledge** on the card. There's no Azure alert to acknowledge.
- The alert in Azure Monitor: its history and its action groups never see it.
- The Azure alert's own description. The card names the failing signals of the entity instead.

The card has the buttons **Alert in Grafana**, **Health model** and **Mute**. A thread line says when the state gets
worse and when it recovers.

When a model uses Grafana alerts, the plugin doesn't read Azure's alerts for it, so nothing is posted twice.

Alerts don't propagate. Each entity alerts on its own state. A parent alerts for a failure below only when the state
rolls up to it, and that follows the child's **impact** (Standard, Limited or Suppressed), as in Azure: an entity set to
Suppressed doesn't make its parent fail, so the parent's alert doesn't fire for it.

## Choose the source

1. On **Models**, select the Azure Monitor health model's row, then its **Settings** tab.
2. Under **Alerts source**, pick **Azure alerts** or **Grafana alerts**.
3. Select **Save** in the **Settings** box.

The teams that own the model and Grafana Admins can change it. Each model has its own source; a new model
starts on Azure alerts.

A change applies within a minute. The commitment keeps its card: the old source's alert resolves and the new
source's alert updates the same card.

The model's settings show its alerts source.

## For developers

The alerts are built by `states.StateAlerts` and read by the datasource's `firedAlerts` query
(`go doc ./pkg/datasource/alerts` in `plugin/`). Design notes: [Alerting](../design/alerting.md).
