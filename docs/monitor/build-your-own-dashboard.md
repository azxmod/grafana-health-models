# Build your own dashboard

Put the plugin's graph, timeline and daily status into dashboards of your own, next to your other panels. This page
is for dashboard authors.

## Add a library panel

The plugin installs three library panels in the folder **AzX Health Models**:

| Library panel             | What it shows                                                                                                   | Query           |
| ------------------------- | --------------------------------------------------------------------------------------------------------------- | --------------- |
| Health model graph        | The model's entities and how their health rolls up. Select a card for a quick look at the entity and its signals. | `graph`         |
| Health model timeline     | Every entity's health state over the time range, under its parents. Select a row to open the entity.            | `modelTimeline` |
| Health model daily status | Each commitment's worst state per day. A wrench marks a day with maintenance.                                   | `dailyStatus`   |

Before you start, your dashboard needs two variables:

| Name    | Type            | Settings                                                                      |
| ------- | --------------- | ----------------------------------------------------------------------------- |
| `ds`    | **Data source** | Type **AzX Health Models**                                                    |
| `model` | **Query**       | Data source `${ds}`, query type **Variable: models**, sorting off             |

To add a panel:

1. Open your dashboard and select **Edit**.
2. Select **Add** > **Import from library**.
3. Select the panel.

Without `ds`, the panel says it can't find the datasource `${ds}`. A `model` that's empty or unknown shows no data.
The panels' links open the Health model dashboard with the same datasource, model and time range.

A change to a library panel shows in every dashboard that uses it. A plugin update that changes the panel replaces
your change. The panels work on dynamic (v2) dashboards and on classic ones. A v2 dashboard refers to one by its UID
and name:

```json
"panel-1": {
  "kind": "LibraryPanel",
  "spec": { "id": 1, "title": "Health model", "libraryPanel": { "uid": "azxmod-healthmodels-graph", "name": "Health model graph" } }
}
```

## Build a panel from a query

1. Add a **Health Graph** panel and set its query to one from the table above.
2. For the timeline, set **View** to **Timeline**.
3. For the daily status, set **View** to **Timeline** and **Display** to **Daily status**.
4. (Optional) To show other entities than the commitments, set **Rows** to **Chosen entities** and enter their names,
   up to 50. A multi-value variable such as `${entities}` works.

**Daily status** shows one cell per day in the color of the day's worst state: a single Unhealthy minute makes the day
red. A day runs from midnight to midnight in the dashboard's time zone.

## Add a table of commitments or models

Use Grafana's **Table** panel with a query on the datasource `${ds}`:

- **Commitments**: the state, health objective and achieved uptime of the model's commitments.

  ```json
  { "refId": "A", "queryType": "commitments", "modelId": "${model}" }
  ```

- **Every model**: a row per model with its state, commitments and alerts. Add both queries to one panel and a
  **Join by field** transformation on `id`.

  ```json
  { "refId": "A", "queryType": "modelStatus" }
  { "refId": "B", "queryType": "modelObjectives" }
  ```

To open a model's dashboard from its name, add a data link to the `Model` column:

```
/d/azxmod-healthmodels-model/health-model?var-ds=${ds}&var-model=${__data.fields.id:percentencode}
```

## Link a native panel to an entity

The queries **Entity timeline** and **Model timeline** carry each row's entity ID as the label `entity` on the `State`
field. To open the entity on the dashboard from a row of a **State timeline** or **Status history** panel:

1. Open the panel's **Data links**.
2. Add a link with this URL:

   ```
   /d/azxmod-healthmodels-model/health-model?var-ds=${ds}&var-model=${model}&var-entity=${__field.labels.entity}&${__url_time_range}
   ```

On **Entity timeline**, every row of the entity (its signals, **Signals**, **Dependencies**) carries the entity's own
ID, and each child row its child's.

## Show data annotations on another dashboard

Add an annotation query on the **AzX Health Models** datasource with the query type **Annotations**.
