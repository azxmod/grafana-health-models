# Schedule a maintenance window

A maintenance window holds back the alert cards of planned work. This page is for the teams that plan work on their
models, and for Editors. You give it a name, set when it happens (once, or on a repeat) and choose what it covers: one or more health models, with all its entities or chosen ones. The plugin posts nothing
new for what the window covers. The health states stay real, so the views still show what happens.

## What a window does

While a window lasts, for everything it covers:

- No new card is posted, and no thread reply.
- An open card still updates in place. It says **Maintenance**, the window's name, the reason and the end of the window:
  "Maintenance Database upgrade: Schema migration, until 15:07".
- The health states keep their real color. The views add a **Maintenance** badge and a band on the Timeline.

When the window ends, the plugin posts the alerts that still fire, like a [mute](mute-acknowledge-resolve.md) that
ends. An alert that recovered meanwhile isn't posted.

A window works for both [alerts sources](../notifications/alerts-source.md), Azure alerts and Grafana alerts, and for custom health
models. It holds back the cards of every channel.

The [enriched alerts](../notifications/contact-points.md) follow the cards. At the start of a window an open enriched alert resolves.
If the commitment still fails when the window ends, the alert fires again.

**Post alert cards** off on the model's page is a different thing: it stops all cards of a model, for as long as you
leave it off. A window is for work that has an end. A window doesn't change the alerts in Azure or their action groups.

## Health objectives

A window also leaves its time out of the health objective of a **custom** model's commitments that it covers. The
minutes of the window count neither as healthy nor as unhealthy, as far as the plugin keeps the window (past windows
too). The model's page and the graph card show a wrench next to the commitment's value; hover it for "2 h 30 min
maintenance left out of the objective". A repeating window leaves out each occurrence that ran. Azure Monitor health models compute their
objectives in Azure, so a window changes nothing there.

## What a window covers

A window has one or more **targets**, one per model. A target is a model with all its entities, or chosen entities of it.

| Target | Covers |
| --- | --- |
| No entities chosen (**All entities**) | Every entity of the model. |
| Chosen entities | The chosen entities and all the entities under them in the model's graph. |

So one window can cover several entities of one model, several models, each with all its entities (a shared database that several
applications depend on), or entities across models (the same SQL server in two models). A model is in a window once.

A nested entity has its own targets. A target on the entity that nests it doesn't cover the entities inside what it
nests.

### Alerts above a window

A commitment above a window is held too while it fails only because of what the windows cover. The plugin holds its
alert when both are true:

- the entity has no failing signals of its own;
- every Degraded or Unhealthy entity below it's in a window, or fails only because of entities that are.

If something else below it fails, or its own signals fail, its alert is posted as normal. The card names the entities
in maintenance: **Maintenance (Storage account): …, until …**. When another entity starts to fail, the
held alert is posted at the next check.

For example, a window on `storage` holds the alert of Checkout while only the storage account and the entities that
depend on it fail.

## Who may do what

| Action | Who |
| --- | --- |
| Schedule, edit, end now or delete a window | Grafana Editors and Admins. Anyone else needs the right for every model the window covers: a member of the team that owns the model, or of a team assigned the entity. |
| Take one model out of a window of several (**Remove from this window**) | Whoever may maintain that model. The window stays for the others. |
| See a window | Everyone. |

Changing the name, the reason or the times of a window needs the right for all its models, old and new.

## Schedule a window

![The Maintenance page in the Past view: a row per window with its targets, its times and who scheduled it](../images/alerts/maintenance.jpg)


1. Open **AzX Health Models** > **Maintenance** and select **Schedule maintenance**.
2. In **Details**, enter a **Name**, up to 60 characters, and a **Reason**, up to 200 characters, on as many
   lines as you need. Both are required, marked with a star, and the form says so when you select **Schedule** without
   them. The lists and the cards show the name, and the cards show the reason.
3. In **Schedule**, choose **Repeats**: **Once**, or **Every** ([below](#repeat-a-window)). For **Once**, set
   **Starts** (a date and time, now by default) and **for** how long: 30 min, 1 h, 2 h, 4 h, 8 h, 1 day or **Custom…**
   with hours and minutes. Small text after **for** says when it ends ("ends 20 Nov 00:47"). A window lasts up to 90 days.
   The time zone is at the top right of the box, as the full name with its offset ("Europe/Madrid · UTC+01:00"). It's
   your browser's by default; select it to search the zones by any part of the name. **Starts** is entered in that zone,
   and the window keeps it. A repeating window's row says its rule in the window's own zone, and names the zone when it
   isn't yours ("Every Sun 03:00 – 05:00 (UTC)"); **From** and **To** are in your zone.
4. In **Targets**, open **Select targets**. One window opens with a search box and every model as a top row (its
   icon, name, a checkbox and a chevron), and its entities by level under it, read when you open the model. Tick a model
   for all its entities. To narrow a model, open it and tick entities instead: the model then shows partly ticked. A chosen
   entity covers everything below it, so those show as included and can't be ticked; picking a parent folds the picks below
   it into it. The search keeps the ancestors of what matches. Select **Apply**. The box then shows a card per
   model, like the subscriptions in a model's settings: the model's name in bold, the badge **Entities** when you narrowed
   it, **Remove** at the right and a second line, "All entities" or the chosen ones ("Payment gateway, Fraud check").
   **Remove** drops a card at once: nothing is saved until **Schedule**. A select on a card opens the window at that model.
   At least one target is required.
5. Select **Schedule** in the footer, which stays at the bottom of the drawer.

![The Schedule maintenance drawer with the Details, Schedule and Targets boxes](../images/alerts/schedule-maintenance.jpg)

The same form opens from four places, always as a drawer:

| From | What's filled in |
| --- | --- |
| The **Maintenance** page, **Schedule maintenance** | Nothing. |
| A model's settings under **Settings**, **Schedule maintenance** | The model as the first target. |
| The link `/a/azxmod-healthmodels-app/maintenance?schedule=1&model=<id>`, with `&entity=<name>` for an entity | The model, and the entity, as the first target. Use it in links from your own dashboards. |
| An entity's drawer on the Graph view, **Schedule maintenance** | For the root entity, all entities. For any other entity, that entity and everything below it. The drawer shows the form in place of the entity, with **Back**, so you stay on the dashboard. |

## Repeat a window

A window that repeats is one rule, in the shape of Azure Update Manager's maintenance schedule. Choose **Every** and
set:

| Field | Meaning |
| --- | --- |
| **Every** | A number and **days**, **weeks** or **months**, after the choice **Every**: every 2 weeks, every month. The count starts from **Starts on**. |
| **On** (weeks) | The weekdays, several allowed. Weeks start on Monday. |
| **On** (months) | **Day**: one or more days of the month, 1 to 31. A month without the day, such as the 31st in February, has no occurrence. Or **The**: one or more of first, second, third, fourth and last, and one weekday, with an **offset** of 0 to 6 days. The second Tuesday plus 4 days is the Saturday after Patch Tuesday, which may fall in the next month. |
| **at** | The start time of day. |
| **for** | How long each occurrence lasts. |
| **Starts on** | The first date an occurrence may be on, today by default. |
| **Ends** | **Never**, or **On date…**: the last date an occurrence may start on. |
| Time zone | At the top right of the box. The browser's by default. The times are the wall clock in that zone, so 02:00 stays 02:00 when summer time begins or ends. |

The line at the end of the box says it in words, with the next occurrence: "Every 2 weeks on Sun 02:00 – 04:00, next:
22 Nov", "Every month, second Tue +4 days 02:00 – 04:00, next: 12 Dec", "Every month, days 1 and 31 (skips shorter
months) 02:00 – 04:00". A window must last less than the gap before the next occurrence. The form refuses an overlap
and says how long the gap is.

A repeating window is one row on the Maintenance page, with a repeat icon after its name. Under the name its rule reads
"Every Sun 02:00 – 04:00". **From** and **To** show the next occurrence, or the running one. Each occurrence holds
alerts back like a window of its own. When one ends, the row moves on to the next, and the occurrence that ran is on
**Past**, with the same icon. The plugin works the next occurrence out from the rule, so a stop or a restart loses nothing; an
occurrence that began and ended while the plugin was stopped leaves no record.

- **End now** ends the running occurrence only. The next one starts as scheduled.
- **Edit** and **Delete** act on the whole series. **Delete** also ends a running occurrence and ends the series; the
  occurrences that ran stay on **Past**.
- Editing a running series changes the rule from the next occurrence on. The running occurrence keeps its start and
  end. A running window can't change between **Once** and **Every**: end it first.
- A series with **Ends** in the past stays a past window after its last occurrence.

## Edit, end or remove a window

The page is one list with two tabs, and **Schedule maintenance** at the left of the row of the tabs. **Scheduled** is the default, **Past** is `?tab=past`. The **Team** filter beside the
tabs is the one on the Commitments page, with the same choice. On this page it keeps the windows that cover a model the
team owns or acts on. The lists are paged: 50 windows at a time, with the page in the address (`?page=`). Each row is one window, on two lines: its **Window** (the name, with the reason in a tooltip,
and under it the models and entities it covers), then **From**, **To**, **Left** and **By**, who scheduled it. Hover over a
time for the full date and time.

- **Scheduled** lists the running windows first (the one ending soonest first), with a blue bar, then the upcoming ones,
  soonest first, with a grey bar. **Left** is the time left of a running window and "in 2 h" for an upcoming one.
  - **End now** ends a running window, after you confirm: the question names the window and its models. The alerts that
    still fire are posted. Each row has its actions in three fixed places: **End now**, **Edit** (the pencil) and
    **Delete** (the bin), so they line up.
  - **Edit** opens the form with the window's values. What you can change depends on when:

    | Window | You can change |
    | --- | --- |
    | Upcoming | Everything: the name, the start, the end, the reason and the targets. |
    | Running | The name, the reason, the targets and **for**, which moves the end (it must stay ahead; to stop it use **End now**). **Started** shows the start and is fixed. |
    | Past | Nothing. |

    When you take a target out of a running window, its held alerts are posted as far as they still fire, as when a window
    ends for them. A target you add holds its alerts from then on. **Delete** (the bin) removes an upcoming window
    after you confirm.
  - The buttons show for everyone. A save without the right is refused (403), and the page says so.
- **Past** lists the windows that ended in the last 30 days, latest first. **Left** is how long a window ran, with
  "ended early" when someone ended it before its end. It's read-only.

If someone else saved the window after you opened it, your save is refused. The drawer says who changed it and shows
what they saved, and you make your change again. The same happens when the window has ended meanwhile.

## What you see

| Where | What it shows |
| --- | --- |
| The Graph view | A **Maintenance** badge on the card of each entity in a window. The state keeps its color. |
| The entity's drawer | The row **Maintenance** with the end, and **Schedule maintenance**. |
| The Timeline and the entity view | A shaded band over the window, on the row of each entity it covers. |
| The **Maintenance** tab of the model's dashboard | The model's windows (active, upcoming and past) as a table with their name, targets and reason, and a **Schedule maintenance** link. Everyone who sees the dashboard sees the table. |
| A model's page, **Maintenance** tab | The model's windows, two lines each: the name, then from – to and the time left. **Edit**, and **End now** or **Delete** for a window of this model alone. A window of several models has **Remove from this window** (a minus in a circle) instead. It takes this model out, and the window stays for the others. |
| The model's page, **Commitments** tab, and the graph card | A wrench next to a custom model's commitment, with the maintenance time left out of its objective. |
| The alert card | The line **Maintenance**, with the window's name, the reason and the end. |

The plugin also writes each window as one Grafana annotation, from its start to its end, with the tags `azx-model` and
`azx-entity` (one for each model and entity of the targets) and `kind=maintenance`. You can show it on any dashboard
with an annotation query on tags.

## Windows and mutes

A window and a [mute](mute-acknowledge-resolve.md) work together. A notification stays held back until both have ended.

## Use the API

A pipeline can schedule a window before a deployment. Use a Grafana service account token with the Editor or Admin role. The resource is under the plugin's path.

| Call | What it does |
| --- | --- |
| `GET /api/plugins/azxmod-healthmodels-app/resources/maintenance` | Lists the windows. `model_id` (a window with a target on it), `from` and `to` narrow the list. |
| `POST …/maintenance` | Schedules a window. |
| `POST …/maintenance/<id>/end` | Ends an active window now; of a repeating window, the running occurrence. |
| `PUT …/maintenance/<id>` | Edits an upcoming or running window. The body is the one of a `POST`, with `rev`. A running window keeps its start; `end` or `duration` (from now) must be ahead. |
| `DELETE …/maintenance/<id>` | Removes a window; a repeating window with all its coming occurrences. |

The body of a `POST` is JSON.

| Field | Meaning |
| --- | --- |
| `name` | The window's name, up to 60 characters. Required (400 without it). |
| `targets` | A list, at least one, one per model. Each has `modelId` (as the home page and `modelList` give it) and optionally `entities`, a list of entity names; each covers everything below it. Without `entities` the target is the Model, all its entities. |
| `start` | An RFC 3339 time. Leave it out to start now. |
| `end` or `duration` | An RFC 3339 time, or a length such as `90m` or `2h`. One is required, unless `repeat` is set. |
| `zone` | The IANA time zone a once window was entered in, such as `Europe/Prague`. Optional; the answer carries it. |
| `repeat` | The rule of a repeating window, in place of `start`, `end` and `duration`: `interval`, `unit` (`day`, `week` or `month`), `weekdays` (0 is Sunday), `daysOfMonth`, `ordinals` (1 to 4, or `-1` for the last, with one weekday in `weekdays`), `offsetDays` (0 to 6), `at` (`HH:MM`), `minutes`, `location` (the time zone), `startsOn` (`YYYY-MM-DD`, today when left out) and `until`. The window's `start` and `end` are then its current occurrence, and `status` is that one's. 400 for a rule that's not complete, and for an occurrence longer than the gap before the next. |
| `reason` | Up to 200 characters, on one or more lines. Required (400 without it). |
| `rev` | `PUT` only, required (400 without it): the `rev` of the window you read. A different one is refused with 409, and the answer has the current window and who changed it. |

```sh
curl -X POST "$GRAFANA/api/plugins/azxmod-healthmodels-app/resources/maintenance" \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"name": "Database upgrade", "targets": [{"modelId": "custom/online-shop", "entities": ["storage", "queue"]}], "duration": "30m", "reason": "Database upgrade"}'
```

The answer is the window, with its `id`, its `rev`, its `status` (`upcoming`, `active` or `past`), its `name` and its targets with the models' names and the entities' titles. A `warning` says what didn't work without undoing the
change, such as the band on the Timeline. A request that can't be scheduled answers 400 with the reason in `message`:
no name, no target, a model twice, an unknown model or entity, a rule that overlaps itself. A
caller without the right for a target answers 403.

## When it doesn't work as you expect

- The card still posted: the window may not have started, or the entity may be outside it. Check the **Scheduled** tab.
- A nested entity's alert still posted: a window doesn't reach into nested entities. Add that model as a target.
- The band is missing: the plugin writes it as its service account. Check its permissions in
  [Prepare Grafana](../install/your-own-grafana.md#let-the-plugin-manage-its-service-account).
- You can't schedule: you are a Viewer who owns no model of the window. Ask an Editor, or the model's owner team.
