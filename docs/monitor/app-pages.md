# Find your way in the app pages

The AzX Health Models app plugin has its own pages for the models, their commitments, their alerts and their
maintenance windows. This page is for everyone who watches health models: it shows what each page lists and how to
narrow a list down. The pages look the same for Azure Monitor health models and custom health models.

## Open the app

1. In Grafana's menu, open **Observability** > **AzX Health Models**.
2. Choose a page tab: **Commitments**, **Models**, **Alerts** or **Maintenance**.

**Settings** and **Diagnostics** are the entries under **AzX Health Models** in the menu. See
[Plugin settings](../administration/plugin-settings.md) and [Diagnostics](../administration/diagnostics.md).

Every page has the same buttons at the top right:

| Button         | What it does                                                                                     |
| -------------- | ------------------------------------------------------------------------------------------------ |
| **Dashboards** | Lists the plugin's dashboards. The first item is the dashboard of the page's model.              |
| **Settings**   | Opens the **Settings** page.                                                                     |
| **Refresh**    | Reads the page's data again. It's on the pages that show data.                                   |

## Commitments page

**Commitments** lists the models that have at least one commitment, the worst state first. A commitment is an entity
with a health objective (see [Concepts](../get-started/concepts.md#commitment)). The list shows the models your Grafana
teams own, act on or follow.

![The Commitments page: one row per model with its state, a 24-hour state strip and the owner team](../images/get-started/commitments.jpg)

Each row has the same columns:

| Column    | What it shows                                                                                                                                         |
| --------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| Model     | The name, with a bar in the model's state color at the left. A red bell means alerts fire on the model. Under the name: the model's type, its owner team, its tenant when there are several, and **nested in N** when other models nest it. |
| State     | The health state as text, in its color.                                                                                                               |
| Last 24 h | A strip of the model's state over the last 24 hours. Hover over it for the state and the times. A hatched part is before the source keeps history.   |

At the end of each row, **Open model** (the sitemap icon) opens the model's dashboard. Select anywhere else on the row
to open the [model's page](graph-and-entity.md).

A model file that doesn't validate shows as its own row, with every error. See
[Find mistakes in a file](../health-models/custom/write-a-model.md#find-mistakes-in-a-file).

## Models page

**Models** lists every model in the same rows as **Commitments**. It has two views:

- **All** lists every model. It's the view the page opens on.
- **Favorites** lists the models you starred. Your favorites are yours alone.

![The Models page: every model in rows with its state, its 24-hour strip and a star](../images/monitor/models.jpg)

To add a model to your favorites, select the star on its row. Select it again to remove the model.

To choose the model dashboards open on:

1. Open **Models** > **Favorites**.
2. On the model's row, select **Make default**.

The row then shows **Default**. Select it again to clear it. Without a default of your own, dashboards open on the
first default model of your first team that has one. Removing a favorite doesn't change your default.

## Alerts page

**Alerts** lists the alerts of the health models in three views:

| View           | What it lists                                                                                                                                           |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Firing**     | The alerts that fire now, the most severe first, then the one that has fired longest. It's the view the page opens on.                                 |
| **History**    | The incidents in the time range of the picker at the top right, newest first. An entity that went from Degraded to Unhealthy and back is one row.      |
| **Open cards** | Every card still open in a channel, one row per card. Use it to find a card left open, for example for an alert that no longer fires.                  |

![The Alerts page in the Firing view: a row per firing alert with its incident number, severity, status, model and entity](../images/monitor/alerts-firing.jpg)

The columns are **Incident**, **Severity**, **Status**, **Model**, **Entity**, **Fired** and **Firing for**.
**Incident** is the [incident's number](../alerts/alert-timeline.md#find-an-incident-by-its-number), such as `#123`. On
**History**, **Resolved** takes the place of **Firing for**, and **Status** says how the incident ended:

| Status                | The incident ended because                                                        |
| --------------------- | --------------------------------------------------------------------------------- |
| **Recovered**         | The entity is healthy again                                                       |
| **Resolved manually** | Someone resolved it                                                               |
| **Paused**            | Its alert rule was paused                                                         |
| **Closed**            | The rule was removed, **Post alert cards** was turned off, or Grafana lost the alert |

![The Alerts page in the History view: the incidents of the time range with how each one ended](../images/monitor/alerts-history.jpg)

To open an incident by its number, enter `#123` or `123` in the search box and press Enter.

An Azure Monitor health model that uses Grafana alerts isn't listed on **Firing**. Its row on **Commitments** counts its
unhealthy entities.

### The alert drawer

Select a row to open the alert's drawer. Its title has the severity and the status: **Firing**, **Muted**, **Ack**
(acknowledged in Azure), **Recovered**, **Resolved manually**, **Paused** or **Closed**. Under the title are buttons
for the model's page and the dashboard, and **Acknowledge** for an Azure alert.

When the alert has an open card, the **Handle** box mutes or resolves it. See
[Mute, acknowledge and resolve](../alerts/mute-acknowledge-resolve.md). The **Timeline** box lists what happened to the
alert. See [Alert timeline](../alerts/alert-timeline.md).

### Cards that say Grafana can't read the models

An open "Grafana can't read Azure" card is a row of **Open cards** too, one per team and channel it went to. Its title
and cause take the place of the entity and the model. Its drawer shows the **Cause** box and the card's timeline. The
card closes when the reads work again, so there's nothing to mute or resolve. See
[Troubleshooting](../notifications/troubleshooting.md#when-grafana-cant-read-the-models).

## Narrow down a list

Each list page has one row above the list. At the left is the view switch, then the search box. At the right are the
filters and **Clear**.

| Control      | What it does                                                                                                                                                                         |
| ------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Search       | Narrows the list as you type, by the model's name (**Commitments**, **Models**), the model or entity name (**Alerts**), or a window's name, reason, models and entities (**Maintenance**). |
| **Tenant**   | Shows one tenant's models. It's there when your models are in two or more tenants. See [Tenants](../administration/tenants.md).                                                       |
| **Team**     | **My teams**, **All**, **No owner** or one team. Grafana remembers your choice. Grafana Admins and people in no team start on **All**.                                              |
| **Filters**  | The other filters, with the count of those that are set: **Type** and **State**, and on **Alerts** also **Severity**, **Model** and **Entity**.                                     |
| **Clear**    | Sets every filter and the search back to its default.                                                                                                                                |

A filter that isn't at its default has an **×** in its field, which sets that one filter back. The search, the filters
and the view are in the page's address, so a link opens the same list. For example, `alerts?model=<model ID>` opens
**Alerts** filtered to one model.

### Sort a list

Every list sorts on its column names. Select a column name to sort by it, select it again to reverse the order, and
select it a third time to go back to the list's own order. An arrow marks the column. A cell with nothing in it goes
last. The sort is in the address (`?sort=model`, `?sort=-fired`), so a link carries it.

### Move between pages of a list

**Models**, **Favorites**, **Alerts** > **History** and the **Teams** tab show 50 rows at a time. With more rows, page
buttons appear under the list. The page is in the address (`?page=2`). Changing a filter or a view goes back to page 1.
**Commitments**, **Firing**, **Scheduled** and **Resource types** show every row.
