# Custom health models

A custom health model is a health model you write yourself, as a YAML file. Its signals are queries on any datasource
in Grafana, such as Prometheus, Loki, SQL or Azure Monitor. Grafana works out the health states, keeps their history
and alerts on them. You don't need Azure.

A custom model uses the same building blocks as an Azure Monitor health model: entities, relationships, signals,
impact, roll-up rules and health objectives. See [Concepts](../../concepts.md).

## In this section

| Page | What you learn |
| --- | --- |
| [Write a model](write-a-model.md) | Write your first model, step by step. |
| [Field reference](reference.md) | Every field of the file, with its allowed values. |
| [Edit in VS Code](vs-code.md) | Get completion and errors while you type. |
| [Deploy your models](deploy.md) | Where the files go, locally, in an image or on a mount. |
| [Custom models API](../../custom-models-api.md) | Keep models in the plugin's database and manage them from Terraform or a script. |

## How a custom model is evaluated

The AzX Health Models app plugin evaluates every custom model in the background, all the time.

1. Each signal's query runs on its refresh interval. A signal without its own `refreshInterval` uses **Evaluate signals every** on the app plugin's
   **Configuration** page, **Custom models** tab (one minute by default). It runs as the plugin's service account.
2. The signal's reducer turns the result's points into one value. By default it takes the last point. It can
   also take the mean, the sum, the smallest or the largest.
3. The rules turn the value into a state. The unhealthy rule wins over the degraded rule.
4. Each entity's state rolls up from its signals and its children. See [Health rollup](../../concepts.md#health-rollup).
5. Every state change is stored as history.

A new model shows Unknown until every signal has a result. Then all its states appear at once.

## Failing signals

A signal whose query fails, or returns no number, is Unknown. The signal's error shows as its result in the
Signals table. The home page shows "N signals failing" next to the model's state, so a broken query doesn't hide
behind a Healthy entity.

An Unknown signal doesn't make its entity Unknown. An entity with one Healthy signal and one failing signal is
Healthy, as in Azure.

## History

Every state change of an entity or a signal is stored in the plugin's database. The timelines, the signal charts and
Achieved read it. Without the database a custom model can't be read at all: the plugin can't tell what its states were
before, so the model stays not ready until the database opens.

- A signal's chart steps from change to change. It shows the changes and the latest value, not every query result.
- The history is in the plugin's [database](../../settings.md#database), and the plugin keeps it 400 days
  (**History kept** on the Database tab, `GRAFANA_HISTORY_RETENTION`). Grafana's annotation cleanup does not touch it.
- While the plugin is stopped nothing is evaluated: the timeline shows **Unknown** from the last evaluation until the
  plugin runs again, as it does for an Azure model. An alert that was open stays the same alert when the entity is in the
  same state again afterwards.
- Alerts and commitments look back 30 days, whatever the history keeps. An alert that is still open does not expire.

## Add data annotations to an entity

A data annotation is a deploy, an incident or a change on an entity's timeline, like a data annotation in Azure. You
add one as a Grafana annotation with two tags:

| Tag | Value |
| --- | --- |
| `azx-model:<model name>` | The model's name, such as `azx-model:online-shop`. |
| `azx-entity:<entity name>` | The entity's name, such as `azx-entity:checkout`. |

The annotation's text is the data annotation's text. Any other tag becomes a detail. A tag of the form `key=value`,
such as `version=1.2.3`, shows as a key and a value.

To add one manually, hold Ctrl or Cmd and select a point on a time series panel.

To add one from a pipeline or a script, call Grafana's annotations API with a service account token that has the
Editor role:

```sh
curl -X POST https://<your Grafana>/api/annotations \
  -H "Authorization: Bearer <service account token>" \
  -H "Content-Type: application/json" \
  -d '{
    "time": 1767261600000,
    "text": "Deployed checkout 1.2.3",
    "tags": ["azx-model:online-shop", "azx-entity:checkout", "kind=deploy", "version=1.2.3"]
  }'
```

`time` is in milliseconds since 1970. Leave it out to use the time of the call.

The data annotations show as diamonds on the entity's row in the overview's **Timeline** tab, on the entity view's
timelines, and in the entity details pane. See [Views](../../views.md#data-annotations-on-entities). Annotations
without both tags aren't data annotations, and the plugin's own state-change annotations aren't either. Tags are
case-sensitive.

## Alerts

The plugin's alert rule covers custom models too. An entity alerts when it has `alerts` in the file and turns Degraded
or Unhealthy: the alert resolves at the next change, and a change from Degraded to Unhealthy is a new alert. An entity
without `alerts` never alerts. See [Alerts](write-a-model.md#alerts).

- The severity is the one the entity's `alerts` sets for the state, `Sev0` to `Sev4`.
- The card lists the signals that caused the state, with their values.
- The card has no Acknowledge button and no Azure links.
- Mute, owners and subscriptions, and maintenance windows work as for Azure. See [Notifications](../../notifications/README.md).

An alert comes up to one check interval after the state change. The check interval is a datasource setting, 30
seconds by default.

## How custom models differ from Azure

- Rules compare with fixed thresholds only. Azure's dynamic thresholds aren't available.
- A custom model can nest other custom models. It can't nest an Azure model yet.
- There's no Resource Health and no Azure portal link.
- History lasts as long as Grafana keeps its annotations, not 30 days.

Planned work, such as models from Git, import from Azure and discovery, is on the [project board](https://github.com/orgs/azxmod/projects/2).

## Before you run custom models

- **One Grafana evaluates.** Run custom models on one Grafana instance. Several instances would each run every
  query. Support for several instances is planned.
- **Who sees what.** The evaluator queries as the plugin. A viewer sees a model's states even when they can't query its
  datasources.
- **Without Azure.** Custom models work when the datasource has no working Azure sign-in.

## For developers

The source is the package `pkg/engine/sources/custom` (`go doc ./pkg/engine/sources/custom` in `plugin/`). Design notes:
[Custom health models](../../design/custom-health-models.md).
