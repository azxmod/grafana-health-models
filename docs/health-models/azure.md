# Show Azure Monitor health models

The AzX Health Models app plugin reads your Azure Monitor health models straight from Azure. It shows every model its identity can read:
the entities, relationships, signals, states and their history. It only reads; the one optional write is
acknowledging an alert.

To learn what Azure Monitor health models are and how to build one, see Microsoft's
[health models overview](https://learn.microsoft.com/azure/azure-monitor/health-models/overview).

## Connect Azure

The plugin's datasource needs an Azure identity that can read the models.

1. Choose an identity for Grafana:
   - a **managed identity**, when Grafana runs in Azure (recommended);
   - a **workload identity**, when Grafana runs on Kubernetes;
   - an **app registration** with a client secret.
2. Give the identity the roles in [Permissions](#permissions), at a scope that contains your models. A scope can be
   the models, their resource groups or their subscriptions.
3. For a managed identity, turn it on in Grafana's configuration and pass it to the plugin:

   ```ini
   [azure]
   managed_identity_enabled = true
   managed_identity_client_id = <the identity's client ID>
   forward_settings_to_plugins = azxmod-healthmodels-datasource
   ```

4. In Grafana, go to **Connections** > **Data sources** > **AzX Health Models**.
5. Under **Authentication**, pick the identity, then select **Save & test**.

**Save & test** reports whether it can reach Azure and how many custom models it loaded.

Workload identity and app registrations are supported, but they haven't been tested yet. The sign-in options and
their settings are in the [Settings reference](../reference/settings.md#sign-in-to-azure).

## Permissions

The identity needs two roles:

| Role                                             | Why                                                                                            |
| ------------------------------------------------ | ---------------------------------------------------------------------------------------------- |
| **Reader**                                       | Lists the models and reads their entities, relationships, signals, alerts and Resource Health. |
| **Health Models History Reader** (a custom role) | Reads the history of states and signal values, and the entities' data annotations.             |

Reader isn't enough on its own. The history and annotation calls are actions, which Reader doesn't include. Without
the custom role, the graph and the current states work, but the timelines, signal charts, Achieved and notes don't.

To acknowledge alerts from the card, add a third custom role, **Health Models Alert Acknowledger**.

The full list of calls and permissions, with the custom roles' definitions, is in [Azure permissions](../reference/azure-permissions.md).
Grafana shows a short version on the plugin's Overview tab.

The datasource only reads the models' results. It needs no access to the workspaces and resources behind the
signals. Azure evaluates those with the model's own managed identity.

## What you see

- Every model the identity can read, on the home page and in the model picker.
- The Graph and Timeline views, the entity details and the entity view. See [Views](../monitor/app-pages.md).
- Entities that nest other entities, with links to their own overview. See [Nested entities](#nested-entities).
- Azure Monitor alerts that the models raised, as badges and in the Alerts tables.
- Resource Health events of an entity's Azure resource.
- Links to the entity, its resource and its alerts in the Azure portal. The portal uses your own Azure permissions.

With a few settings you also get the following: the alerts source in the model's settings, the resource
type names on the **Settings** page (**Health models** > **Settings**, Grafana Admins change them). A link
from each signal to its query in Explore, through Grafana's Azure Monitor datasource, comes from the **Azure Monitor
datasource** setting on the AzX Health Models datasource's own page.

A PromQL signal (a Prometheus metrics query on an Azure Monitor workspace) is drawn as its own line, next to the
values the health model recorded, and has an Explore link too, when Grafana has a Prometheus datasource on that
workspace. Add one in **Connections** with the workspace's query endpoint as its URL and an Azure sign-in whose identity
has **Monitoring Data Reader** on the workspace. AzX Health Models finds it by that address; when several datasources
have it, the first by name wins. If the URL differs, or you want to choose one of several, name
the datasource in the AzX Health Models datasource's setting `prometheusDatasources` (the workspace's resource ID and
the datasource's UID, see [settings](../reference/settings.md)). Without one, the row shows the recorded values and says how to
add the datasource.

| Setting                                                | What you get                                                                                                                                            |
| ------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Alerts source** (model settings)                     | Whether Azure's alert rules or the plugin raise the model's alerts. See [Choose the alerts source](../notifications/alerts-source.md).                  |
| **Resource types** (Settings > Resource types, Admins) | The names and icons on the graph's cards, one catalog at a time: Azure, AWS, GCP and Custom. See [Name your resource types](../administration/resource-types.md). |

## Nested entities

In Azure, an entity can stand for another health model: its Azure resource is that model, or one of its entities.
The plugin shows it as an ordinary entity.

- Its state is the state Azure reports for it, which comes from the top entity of what it stands for. It rolls up
  into the entities above it like any other.
- A heart icon marks it. Its details have an **Entities** row with **View graph** and **View timeline**, which open
  the entities it stands for.
- It's Unknown while those entities are, for example while their external signals have no recent report.
- With **Expand nested entities** on the graph panel, and in the image of an alert card, a Degraded or Unhealthy
  nesting entity opens to the failing entities below it. See [Settings](../reference/settings.md) for **Nesting depth**.
- A nested entity is its own target for maintenance, mutes, notifications and Diagnostics.
- An entity that only nests an entity or the root of another model is drawn as one card with what it nests. It has no
  signals, no resource and no child entities of its own. The graph doesn't draw two cards of the same name.
- The card is named for the nested entity and has its resource type and failing signals. The nesting entity's own name is
  under it when it differs.
- The card keeps the nesting entity's state (Azure takes it from the nested entity), alerts and maintenance. A select picks
  it like any card. The mark on it, an entity of another model, opens the nested model on that entity.
- What the nested entity nests in turn folds into the same card.
- An entity that also has signals or other children stays a card of its own.
- Only a graph that opens the nested models (**Expand nested entities**, the model page, an alert's image) is drawn this way.

## Add a data annotation from a pipeline

A data annotation is a note on an entity, such as a deploy. A pipeline or a script adds one with the Health Models
API. The plugin shows it on the entity's timeline and in the **Data annotations** tab within about 2 minutes,
because the plugin keeps what it read from Azure for that long.

```sh
az rest --method post \
  --url "https://management.azure.com/subscriptions/<subscription>/resourceGroups/<resource group>/providers/Microsoft.CloudHealth/healthmodels/<model>/entities/<entity>/addDataAnnotation?api-version=2026-11-01" \
  --body '{"description": "Deploy 1.2.3", "annotationDetails": {"kind": "deploy", "version": "1.2.3"}}'
```

The caller needs the permission `Microsoft.CloudHealth/healthmodels/entities/addDataAnnotation/action`. Reader
doesn't include it. The plugin's identity doesn't need it, because the plugin only reads annotations.

| Field               | Limit                                                                                            |
| ------------------- | ------------------------------------------------------------------------------------------------ |
| `description`       | 4096 characters. It becomes the annotation's text.                                               |
| `annotationDetails` | At most 10 key-value pairs, each value up to 256 characters. They show as the annotation's tags. |

## Move or recreate a model

A model's ID is its Azure resource ID. The plugin reports what's in Azure and carries nothing over from one ID to
another.

- A model deleted and created again with the same name in the same resource group has the same ID. It keeps its
  settings, history, mutes and incident numbers.
- A model moved to another resource group or subscription, or created again in another group or subscription, is a new
  model to AzX Health Models.

What starts fresh on a new model:

- its owner and teams, **Post alert cards** and the other model settings;
- the maintenance windows and mutes that named the old model;
- the recorded health history, the incident numbers and the alert timeline.

What happens to the old model's data:

- Its settings, owner and teams stay, but nothing is posted for a model that isn't listed. When the model has been
  missing from the model list for 30 days, the plugin removes them, with its mutes, held notifications and
  maintenance targets.
- Its health history, incident numbers and alert timeline stay under the old ID until their retention ends
  (**History kept** and **Timeline kept**, [Settings](../reference/settings.md)). They're not shown on the new model.

To set up the new model, open it on the **Health models** page. Set its owner and teams again, as
[Teams and owners](../notifications/owners.md#take-a-model) describes. Schedule the
maintenance windows again on the **Maintenance** page. There is no way to carry a model's settings and history over to
its new ID from the pages. It would mean editing the plugin's database manually, which is harder than setting the owner
and teams up again, so set it up again.

A model created again in another group has nothing to carry over.

Azure's alerts can keep naming the resource group the model had before the move. The plugin matches an alert to a model
by its full ID, else by subscription and model name, when exactly one model of that name is listed in the subscription.
The alert's own ID stays as Azure returns it. When two models in a subscription share a name, their alerts match
neither, and **Diagnostics** lists the firing ones.

This also holds when a model is created again in another group of the same subscription: the old model's alerts match
the new model by its name. Its alert history shows them, and an old alert that's still firing posts a card. An alert
that names the old group can't be acknowledged from Grafana. Acknowledge it in Azure.

## What Azure limits

- Azure keeps history for 30 days. The views can't show older states.
- New alerts show about a minute after Azure raises them. Azure Resource Graph takes that long to list them. With
  **Grafana alerts** the plugin doesn't wait for Resource Graph.
- Tag changes show after a few minutes, for the same reason.
- Signals with dynamic thresholds show their state, but no threshold lines.
- Prometheus signals have no Explore link. The Azure Monitor datasource has no PromQL.
