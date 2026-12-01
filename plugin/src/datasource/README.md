# AzX Health Models datasource

This datasource is installed as a nested plugin of the **AzX Health Models** app plugin.

It reads health models for Grafana. It serves Azure Monitor health models and custom health models (YAML files) the
same way.

The plugin's dashboards, alert rules and model pickers query it. You can also query it in Explore or in your own panels.

## Show the alerts that fire now

Two queries answer "is anything firing?" for a home dashboard:

| Query                           | What it returns                                                                                        |
| ------------------------------- | ------------------------------------------------------------------------------------------------------ |
| **Alerts** with **Active only** | The alerts firing now, however long ago they fired. A short time range doesn't hide them.              |
| **Alert count**                 | One row: **Active** (firing now) and **Raised** (fired in the time range). It is 0 when nothing fires. |

Both take an optional entity. Use **Alert count** in a Stat panel and **Alerts** with **Active only** in a table. In a
query's JSON they are `"queryType": "alertCount"` and `"queryType": "alerts"` with `"activeOnly": true`.

## What you set here

Open **Connections** > **Data sources** > **AzX Health Models** to set:

| Setting           | What it does                                                                                      |
| ----------------- | ------------------------------------------------------------------------------------------------- |
| Authentication    | How the datasource signs in to Azure: managed identity, workload identity or an app registration. |
| Check Azure every | How often it reads the Azure models' states.                                                      |

## Where the other settings are

Everything else (the default model, notifications, Teams, groups) is set on the Configuration page of the plugin.

The Azure permissions it needs are listed on the Overview page of the plugin.
