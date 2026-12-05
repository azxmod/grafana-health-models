# Find problems with Diagnostics

The **Diagnostics** page lists what AzX Health Models sees is wrong or odd, and since when. Open it in Grafana's menu
under **Observability** > **AzX Health Models** > **Diagnostics**, or from the card on the **Observability** landing
page. The lines are facts: what was seen, where, since when and how often. They're read when you open the page and
kept for 30 seconds.

## Read the lines

Each line has a severity, what was seen, where (the model and the entity), since when and a link to the place that
fixes it.

![The Diagnostics page filtered to one model: two warnings, each with where, since when and a link to fix it](../images/administration/diagnostics.jpg)

| Severity  | Meaning                                                     |
| --------- | ----------------------------------------------------------- |
| `error`   | Something doesn't work: cards or data are lost or not read. |
| `warning` | Something is off and may need you.                          |
| `info`    | A fact you may want to know, such as a model without owner. |

The page shows errors first. When nothing is wrong, it says so.

## Filter the lines

The top row has a switch for the area at the left, and the **Model** filter with **Clear filters** at the right. Both are in the address, so you can share a filtered page.

| Control   | Address       | Shows                                                             |
| --------- | ------------- | ----------------------------------------------------------------- |
| **Area**  | `?area=`      | **All** (no address part), **Plugin**, **Models** or **Entities** |
| **Model** | `?model=<id>` | The lines of one model                                            |

## What it reports

**Plugin** lines are for Editors and Admins, because they carry connection errors; a Viewer's switch has no **Plugin**. Everyone who
can use the plugin sees the **Models** and **Entities** lines. A Viewer sees what's wrong with a model without the error's text; an
Editor or Admin sees the text.

| Area     | Line                                                                                                        |
| -------- | ----------------------------------------------------------------------------------------------------------- |
| Plugin   | This instance lost the state, the plugin has no database (Critical), or the database doesn't answer.        |
| Plugin   | Copying the history of an Azure Monitor health model fails: how often in a row, since when, and the error.  |
| Plugin   | A datasource can't be queried, says its model list is partial or lists no model: old model settings aren't cleaned up.  |
| Plugin   | The history goes back past its retention (**History kept**), so it isn't pruned.                            |
| Plugin   | The Teams bot can't sign in, the state encryption key isn't usable or the Grafana address is refused.       |
| Plugin   | Graph images failed in the last hour.                                                                      |
| Plugin   | Azure reads failed (no answer, a throttle, a page's limit) or took more than ten seconds five times or more in the last hour, with the kinds of read that did (an API and its action, such as `Microsoft.ResourceGraph/resources`). A read of one to ten seconds isn't counted. |
| Plugin   | The last card to a team's channel wasn't delivered, with the reason.                                        |
| Models   | A model has no owner. A warning when the model has a commitment and no team acts on its entities, so its cards reach nobody. |
| Entities | An entity alerting now that no team gets a card for, or that only followers get a copy of, on a model that has an owner, an acting or a following team. Nothing is posted for it. A model with no team at all has only its no-owner line. |
| Models   | A team that owns, acts on or follows a model has no channel, or the owner has none and the model posts. A team Grafana no longer has is left out. |
| Models   | A health model alert is firing but belongs to no listed model: the entity, the model name the alert gives and since when. No card is posted for it. Editors and Admins only. |
| Models   | A model's entities can't be read, a custom model file doesn't validate, or a source can't list its models.  |
| Entities | An entity changed state at least **Flapping** times in the last hour.                                       |
| Entities | An entity or a signal has been Unknown for 30 minutes or more.                                              |
| Entities | A signal, or an entity's Resource Health, returned an error, whatever the entity's state: a warning with when it was last evaluated. Editors and Admins also see the error text. A signal that's also Unknown for 30 minutes or more has one line with both. |

The signal error lines come from the models as their sources last read them. The flapping and Unknown lines come from the health history in the plugin's database, so they cover models whose
history the plugin has recorded.

## Set when an entity is flapping

An entity is flapping when it changes state at least this many times in an hour. The default is 6.

1. Open **Administration** > **Plugins and data** > **Plugins** > **AzX Health Models**, then **Configuration**.
2. Open **Advanced** and set **Flapping** > **Changes per hour**.
3. Save.

It's `jsonData.flappingChanges`, provisioned from `GRAFANA_FLAPPING_CHANGES`. See the [settings reference](../reference/settings.md).

Times in the sentences and in the **Since** column are in your Grafana time zone.


## Rendering

The **Rendering** tab (`?tab=rendering`) lists the graph images the plugin drew for the cards since Grafana started. A
sentence gives the last hour: how many images, the median and the 95th percentile of the time to draw one, and how
many failed or were canceled. Below it, one row for each of the last 100 images, newest first: the time, model, entity,
theme, outcome (ok, error or canceled), the time to draw it, its size and the error. **Failures only** hides the images
that were made. Editors and Admins can read the tab.

A line on the **Diagnostics** tab warns when images failed in the last hour, and links here. The same figures are
metrics at `/metrics/plugins/azxmod-healthmodels-app`. See [Graph images](../notifications/graph-images.md).
