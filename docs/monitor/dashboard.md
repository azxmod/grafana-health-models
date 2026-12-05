# Use the Health model dashboard

The **Health model** dashboard shows one health model and each of its entities: the graph on top, the timelines,
commitments and incidents under it. This page is for everyone who keeps a health model on a screen or shares a link
to an entity. The plugin installs it in the folder **AzX Health Models**.

![The Health model dashboard: the online-shop model's graph on top and the Timeline tab under it](../../plugin/src/img/screenshots/dashboard.jpg)

## Open the dashboard

Open it in one of these ways:

- On a list page, select **Open model** (the sitemap icon) on a model's row.
- On a model's page, select **Open in dashboard**.
- In Grafana, open **Dashboards** > **AzX Health Models** > **Health model**.

The dashboard is read-only, because the plugin updates it. To change it, save a copy, or build your own from the
[library panels](build-your-own-dashboard.md).

## Choose the model

The dashboard has two pickers at the top:

| Picker           | What it does                                                                                                                                                               |
| ---------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Health model** | Lists every model once: your default, your teams' default models, your favorites, the other models, then the nested ones named "<name> · in <model>".                   |
| **View as**      | **My teams** (the default models of all your teams) or one team. Grafana Admins can pick any team. Your last choice is remembered.                                         |

With no model in the address, the dashboard opens on the first model of the list. The time range applies to every
panel. Annotation bands mark the model's maintenance windows and incidents on the timelines.

## Read the model

With no entity picked, the graph shows the model with its nested entities open, as far as the **Nesting depth**
setting allows. The graph works as on the model's page: see [Read the graph](graph-and-entity.md#read-the-graph).
Under the graph are three tabs:

| Tab             | What it shows                                                                                               |
| --------------- | ----------------------------------------------------------------------------------------------------------- |
| **Timeline**    | Every entity's state over time, under its parents.                                                          |
| **Commitments** | The commitments' daily status, and their objectives: achieved over the objective, red when below it.        |
| **Incidents**   | The incidents per day by severity, and the incidents. Select an incident's time to open the alert's drawer. |

## Pick an entity

1. Select a card in the graph, or select the magnifier and enter part of an entity's name.
2. The graph keeps the model and rings the entity's card. Its dependencies and its path to the root stay at full
   strength.
3. Under the graph, the entity tile shows the entity's header, its facts and its tabs, as on the model's page. See
   [Pick an entity](graph-and-entity.md#pick-an-entity).

![The dashboard with Checkout picked: the ringed card in the graph and the entity tile under it](../images/monitor/dashboard-entity.jpg)

To go back to the model, select the root card or the **×** in the entity's header.

The entity is in the address (`var-entity=`), so a link opens the dashboard on it. Once you set the zoom yourself, it
stays while you pick entities. Select **Reset zoom** to fit the graph again.

## Show or hide data annotations

The dashboard has an annotation query called **Health model annotations**. To hide the data annotations, turn it off
at the top of the dashboard.
