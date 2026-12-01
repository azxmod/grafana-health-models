# Read the graph and an entity

A model's page shows the health model as a graph and, under it, the entity you pick: its state over time, its
signals, its incidents and its data annotations. This page is for everyone who investigates a health model. The
[Health model dashboard](dashboard.md) shows the same graph and the same entity.

## Open a model's page

Select a model's row on **Commitments**, **Models** or **Alerts**. The model's page opens on its **Graph** tab.

![A model's page: the health model as a graph with Checkout picked, and Checkout's timeline under it](../images/monitor/model-page.jpg)

The header has the model's name, its state, its owner team and, when models are in two or more tenants, its tenant. At
the right are:

| Button               | What it does                                                                                                     |
| -------------------- | ---------------------------------------------------------------------------------------------------------------- |
| **Copy link**        | Copies a Grafana short link to what you see: the model, the tab, the picked entity and the **Alerts** tab's filters. |
| **Refresh**          | Reads the page's data again.                                                                                     |
| **Open in dashboard** | Opens the model's [dashboard](dashboard.md) in a new tab.                                                       |

The page's tabs are **Graph**, **Commitments**, **Maintenance**, **Alerts** and **Settings**:

| Tab             | What it shows                                                                                                                                 |
| --------------- | --------------------------------------------------------------------------------------------------------------------------------------------- |
| **Graph**       | The graph and the picked entity. Described below.                                                                                             |
| **Commitments** | A row per commitment with its state, its 24-hour strip and **Healthy / objective**, such as "99.2 / 99.5", in red when it's under the objective. |
| **Maintenance** | The model's maintenance windows. See [Schedule maintenance](../alerts/maintenance.md).                                                        |
| **Alerts**      | The model's alerts, in the rows of the **Alerts** page. **Firing** shows what fires now, **History** the last 24 hours.                      |
| **Settings**    | The model's owner, **Post alert cards** and teams. See [Teams and owners](../notifications/owners.md).                                       |

![The Commitments tab of a model's page: a row per commitment with its state strip and healthy share over its objective](../images/monitor/model-commitments.jpg)

**Back** returns to where you came from. After you follow a card into another model, the breadcrumb lists the last
two models you came through. Select a crumb to go back to that model with its card picked.

## Read the graph

The root entity is at the top, and the commitments sit on the row below it. Each card is one entity and shows:

- its icon and name
- its health state, as a colored badge
- its impact, as a circled arrow: one arrow for Limited, two for Suppressed
- its health objective as "achieved / objective %", in red when it's missed
- a warning badge with the number of its signals that are Degraded or Unhealthy
- a bell badge with its incidents in the time range, red while one is active
- a small circled exclamation mark when the entity is Unknown because a signal returned an error (hover over it for the error)

A line runs from a parent to each child, in the child's state color. A dashed line links two commitments where one
depends on the other. A **Limited** child's line has long dashes and a "Limited" label. A **Suppressed** child's line
is faded and labeled "Suppressed". Where two lines cross, one hops over the other with a small arc.

Nested entities are open one row below the entity that nests them, each group on a dashed outline. The models that
nest this one are one row above. A model that several entities nest opens once: the entity that holds the full copy
has a **Shared** mark, and each other one is a closed card with a **Nested** mark. **Context** in the toolbar shows or
hides the other models.

### Move around the graph

The graph opens fitted: the whole graph, never larger than its natural size.

- To move the graph, drag it.
- To zoom, hold Ctrl (⌘ on a Mac) and use the mouse wheel, or use the zoom buttons in the toolbar.
- To see the whole graph again, select **Fit to panel**.
- To find an entity by name, select the magnifier and enter part of its name.

The graph's box takes 72% of the page under the tabs. To change the split, drag the divider. Your split is kept.

## Pick an entity

Select a card to pick its entity. The view moves to center the card, and the box under the graph shows the entity.
Select the root card to go back to the model. A card of another model opens that model's page with the entity picked.

The entity's header has its name and state and the buttons that apply: **Schedule maintenance**, **Azure resource**
and **Open its model** for a nested entity. Under it's a row of facts: objective, incidents, impact, resource type and
tags. Then come the tabs. A tab shows only where the entity has it:

| Tab                  | What it shows                                                                                                         |
| -------------------- | --------------------------------------------------------------------------------------------------------------------- |
| **Timeline**         | The entity, its signals (each a chart) and its dependencies, each a bar of its states over the time range.           |
| **Signals**          | A row per signal: type, state, thresholds, result, when it was last evaluated and a link to its query in Explore.     |
| **Incidents**        | The entity's incidents.                                                                                               |
| **Data annotations** | The entity's data annotations, newest first.                                                                          |
| **Resource Health**  | Events of the entity's Azure resource. Azure Monitor health models only.                                              |

![The entity box with the Signals tab: each signal of Checkout with its state, thresholds, last result and last evaluation](../images/monitor/entity-signals.jpg)

The tab is in the address (`entityTab=signals`), so a link opens it.

### Read a signal

Hover over a signal's name to see how it's evaluated: its query, time grain and refresh interval. A signal that
couldn't be evaluated shows its error in full under its row, and **Last evaluated** says when the source last reported.
Azure retries a failing signal with a growing gap, so that time can be much older than the refresh interval.

For an Azure Monitor health model, the Signals tab links each signal to its query in Explore when the AzX Health Models
datasource has an Azure Monitor datasource set. A Log Analytics signal opens its KQL on its workspace. A metric signal
opens its metric, aggregation and time grain on its resource. A dimension filter carries over only in the form
`Name eq 'value'`.

### Open a nested entity in the timeline

A timeline row that nests another model's entity has an arrow and starts closed. Select the arrow to open it: the
nested entity's signals and dependencies show under the row. Each select opens one level. Picking another entity or
changing the time range closes them.

## Read data annotations

A data annotation is a note on an entity, such as a deploy, an incident or a change someone recorded. It shows as a
diamond on its entity's timeline row. Hover over a diamond to read it. The **Data annotations** tab lists them.

- **Azure Monitor health models**: Azure keeps them on the entity. The plugin reads the last 30 days and keeps what it
  read for 2 minutes, so a new one can take that long to show. To add one from a pipeline, see
  [Add a data annotation from a pipeline](../health-models/azure.md#add-a-data-annotation-from-a-pipeline).
- **Custom health models**: they're Grafana annotations with the tags `azx-model` and `azx-entity`. See
  [Add data annotations to an entity](../health-models/custom/overview.md#add-data-annotations-to-an-entity).

## Time ranges and history

Every view shows the time range of the page or the dashboard. How far back the history goes depends on the source:

| Source                      | History                                                                                                                   |
| --------------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| Azure Monitor health models | 30 days. Azure refuses an older start time.                                                                               |
| Custom health models        | As long as the plugin keeps it: 400 days by default. See [History](../health-models/custom/overview.md#history).            |

Alerts look back 30 days, or the source's retention when that's shorter. When the time range starts before the
source's history, the timelines draw that part as a gray hatched band marked "No history".
