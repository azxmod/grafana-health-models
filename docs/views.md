# Read the views

The AzX Health Models app plugin gives you a model list and one dashboard, **Health model**, for a model and for each of its entities. They look the same for Azure
Monitor health models and custom health models. A few parts only show for Azure, and this page says which.

## Commitments page

In Grafana's menu, open **Observability** > **AzX Health Models**; **Settings** and **Diagnostics** are the entries under it (see [Diagnostics](diagnostics.md)). Every
page of the app has the title **AzX Health Models** with Grafana's page tabs under it: **Commitments**, **Models**,
**Alerts** and **Maintenance**. At the top right are the same buttons on every page: **Dashboards**, **Settings** (a
shortcut to the Settings page) and, where the page has data, **Refresh**. **Dashboards** lists the plugin's dashboards;
its first item is the dashboard of the page's model: your default model on **Commitments**, the open model on **Models**.

The views of a page are a small switch at the left of the row above the list: **All | Favorites** on **Models**,
**Firing | History** on **Alerts**, **Scheduled | Past** on **Maintenance**. **Commitments** has a sentence there ("Last update 1 min ago"). The
search box is next to it, and the filters are at the right of the same row: **Tenant** (with two or more tenants), **Team** and a **Filters** button with the count of the less-used filters that are set (**Type** and **State**; on **Alerts** also **Severity**, **Model** and **Entity**). **Filters** opens a small panel with them; on **Maintenance** it is dimmed, because that list has no more filters. **Clear** ("Clear filters" in its tooltip), the last button of the row, is always there and is disabled while every filter is at
its default; it sets them all back, **Team** included (it forgets the choice Grafana remembered), and takes them out of the address (the search too). A filter that is not at its default also has a **×** in its field, which sets that one filter back; it is on every list
and every view that has filters or a search, including **Settings > Resource types** and the search of the **Icons**
drawer. **Commitments** lists the models with a commitment. It shows at once and fills in on its own.

### The models list

**Commitments** is a row for each model that has at least one commitment (an entity with a
health objective) and that your Grafana teams own, act on or follow, the worst state first. A model that can't be read isn't in it. Without any, the page says **No model has a commitment**. The filters
are at the right, above the list. The **Team** filter chooses **My teams**, **All**, **No owner** (the models without an owner, whatever subscribes to
them; it is there while a model has none) or one team, and Grafana remembers the choice for you. Grafana Admins and people in no team start on **All**. **Type** and **State** narrow the
list. With models in two or more [tenants](#tenants-and-the-tenant-filter), **Tenant** is the first of the filters.

While the models are read, the list shows gray placeholder rows in the shape of the rows. Every source of
models is read at once, and the whole list shows when the last one has answered, so rows never appear one source at a
time. A source that fails shows its error above the list. A refresh keeps the list until the new one is complete. The
empty messages, such as **No health models**, show only after the first read.

Each row has the same columns, so the values line up. A header row names them. The name is the strongest part of a
row, and color marks the state and the alerts: the state text is in its state color, and a red bell shows active alerts.

| Column    | What it shows                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| --------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Model     | The name, with a bar in the color of the model's state down the left edge of the row (hover for the state). A red bell after the name shows that alerts are firing on the model (hover for how many). They are raised in the last 30 days and not resolved. For custom health models an open alert does not expire, and the look-back for the ones that resolved is 30 days. A long name is cut short; hover for all of it. Under the name, in grey, an icon for the model's type (a cloud for Azure Monitor health models, brackets for custom ones; hover for its name) and the owner team, or **No owner**. The tenant shows there too when there are several, then **nested in N** when other models nest this one (hover for their names, eight at most). |
| State     | The state as text, in its state color: **Healthy** green, **Degraded** amber, **Unhealthy** red, **Unknown** grey.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| Last 24 h | A strip with the model's state over the last 24 hours. Hover over a stretch for its state and times. The segments follow one another with no gap, and where several states fall inside one pixel the strip shows the worst. A gray strip means the model has no history to show, and a hatched part is the time before the source keeps history.                                                                                                                                                                                                                                                                                                                  |

At the end of every row are icons in cells of one width, in the same place on every list: **Open model** (the sitemap
icon, a real link to the model's dashboard that does not open the drawer) and, on the **Models** page, the star for your
**Favorites**.
The teams that act on or follow a model are on its **Settings** tab.

A model's notifications are off while its **Post alert cards** switch is off; it is on by default. Otherwise cards are
posted for the alerts of the entities that define them: in Azure, in the entity's alert configuration, or in a custom
model's file, in the entity's `alerts:`. An entity without alerts never alerts, whoever raises the alerts.

The strip loads as the row scrolls into view.

Select a row to open the model's page, and the star to add the model to your **Favorites**.

A model file that doesn't validate shows as its own row, with every error. See
[Find mistakes in a file](health-models/custom/write-a-model.md#find-mistakes-in-a-file).

### All and Favorites

The **Models** page has the views **All** and **Favorites**. **All** lists every model and is the view the page opens on. The
models with a commitment are on the Commitments page. A row of a model that others reference says **nested in N**
after the owner and tenant. The address names the view only for Favorites (`?tab=favorites`).

**Favorites** shows the rows of the models you
starred, in the same order. The filters apply to both views. Select the star on
a row again to remove the model. Your favorites are yours alone. Without any, the tab says how to add one.

Each row here has a **Default** toggle. The default model is the one dashboards open on when you don't choose a
model; without one, they open on the first default model of your first team that has any. **Make default** sets it, one at a time, and the default row
shows **Default**; select that to clear it. Removing a favorite doesn't change your default. Grafana's own **Starred** list can't hold single
models: all models share one dashboard, and Grafana stars whole dashboards.

### The model page

A click on a row opens the model's page, `/models/<model ID>`, on its **Graph**, wherever the row is (**Commitments**,
**Models**, **Alerts** and the other lists). **Back** returns to where you were. The page's own
header has the breadcrumb (**AzX Health Models** > **Models** > the model; after a click through the graph's context,
the last two models you came through too, one crumb each, named for the model, with the card that led on as its
tooltip; a crumb opens that model with the card picked, and a step back to a model you came from shortens the way
instead of lengthening it), the model's name, its state as text in its color and a badge for its owner (**No
owner** in a warning color), and the tenant as a grey badge when models are in two or more tenants. At the right of the
toolbar are **Copy link**, **Refresh** and **Open in dashboard** (the model's dashboard, in a new tab). **Copy link** copies a Grafana short link (`/goto/…`) to what you see: the model, the tab, the entity picked on the Graph and the Alerts tab's view and filters, not the way you came by. The button says **Copied** for two seconds. If Grafana can't make a short link, it copies the full address and the tooltip says why; if the browser blocks the clipboard, a small box shows the address to copy by hand. Short links don't expire unless the Grafana administrator sets `expire_time` under `[short_links]`. Under it are the tabs **Graph**,
**Commitments**, **Maintenance**, **Alerts** and **Settings**; the tab is `?tab=` in the address (the Graph has none).

**Graph** is the model's graph, opened fitted: the whole graph, at most at natural size, so a small graph is not
enlarged. You drag or scroll to move it, the toolbar zooms in and out (**Fit to panel** shows the whole graph again,
**Actual size** is 1:1). The graph sits in a box above the entity's box; the two share the page's height, and the
graph's box is always 72 % of the window below the tabs, whatever the model (you can drag the divider; your split is kept). Nested entities are open one row below the entities that nest them,
each on a dashed outline, and the models that nest this one are one row above, each card named after the entity that
nests it. A model that several entities nest opens once, under the first of them in the graph (the one nearest the top, in the entities' order); the entity that holds the full copy has a **Shared** mark (hover: "Also nested by: ..."), each other entity of them is one closed card with a **Nested** mark (hover: where the full copy is), and a click on it picks the entity that holds the full copy. This model has a solid outline. Outlines carry no names: hover a card to see its model. Pick a nested entity and the outline of its group turns solid and stronger. **Context** in the toolbar shows or hides the other
models.

A click on a card picks the entity (`?entity=`) and shows it in the box under the graph, as the
[dashboard](#the-health-model-dashboard) does: the view moves to center the card at the scale it has, and the box has the
entity's header (its name and state, **Schedule maintenance**, **Azure resource** and **Open its model** where they
apply) with a row of facts, and the tabs **Timeline**, **Data annotations** and **Resource Health** where the model's
source has them (Resource Health only for an entity whose Azure resource it covers, not for one that references a nested entity). With nothing picked the box shows the model's root. A click on the root card returns to it. Every pick centers the card, wherever you had moved the view; a click on the picked card again centers it again. A press on the empty background only drags the view. A click on a card of another model opens that model's page with the entity picked
and the graph fading out and the next one fading in, fitted, with the entity picked; **Back** does the same. A page
opened on a picked entity, by a link or a reload, opens fitted with the pick shown. Your zoom stays through picks and refreshes
until **Fit to panel** (**Reset zoom** while you have set one) shows the whole graph again. The zoom buttons and **Fit to panel**
take about a third of a second; with your system's reduced motion setting on they jump and the pages switch at once.

**Commitments** is a table with a row for each commitment: its **State** in its color, its **Last 24 h** strip and
**Healthy / objective** (the share of the time it was healthy over its health objective, for example "99.2 / 99.5", red
when it is under). A state bar stands at the left of a row's first cell.

**Maintenance** lists this model's windows in the columns of the **Maintenance** page, **Scheduled** (running first)
and **Past**. **Schedule maintenance** opens a drawer. The model is under its title, not chosen. **Starts** is **Now**
or a time; **Ends** is **After** (30 min, 1 h, 2 h, 4 h, 8 h, or ⋯ for another length) or **Until** a time. A box under
the fields says what it does: "Holds back the alerts of the model from now until … (1 h).", in your time zone. A click
outside this drawer does not close it; the close button, Esc and **Cancel** do, and ask first once something is
entered. After **Schedule** it closes and the window is in the list at once.

**Alerts** lists this model's alerts in the rows of the **Alerts** page, without the **Model** column. **Firing** (the
default) shows what fires now, **History** the alerts of the last 24 hours, firing or resolved. **Severity** and
**Entity** filter the list. A click on a row opens the alert's drawer over the page; Esc or its close button closes it.

**Settings** is the **Notifications** box (the owner, **Post alert cards**, and for an Azure Monitor model its alerts source) and the **Teams** box (the
owner, then the teams that act on or follow). Leaving the page with unsaved changes on it is asked about first:
**Discard** or **Keep editing**. See [Teams and owners](notifications/owners.md) and the
[Settings page](settings.md#the-settings-page).

Every drawer has an icon before its title: the team icon in a team's drawer, the entity's icon in an entity's drawer.
Their boxes look the same: the title, a line that says what the box is, the action at the right of the title row and the
**Last change** under what was changed.

## Alerts page

**Alerts** lists the alerts of the health models in three views. **Firing** (the first) shows the alerts that fire now: the
rows are in one order, the most severe first, then the one that has fired longest. A header names the columns:
**Incident**, **Severity**, **Status**, **Model**, **Entity** (**Model** for an alert of the model itself), **Fired** and **Firing for**. **Incident** is the [incident's number](notifications/alert-timeline.md#the-incident-number), such as `#123`; every incident has one, posted or not. **Fired** is when the alert started ("Today 15:46",
"Yesterday 09:12" or a date; hover for the full time). **History** (`?tab=history`) shows the incidents in the time range of the picker at the top right (`?from=now-6h&to=now` in the address), newest first. An entity that
went from Degraded to Unhealthy and back is one row, with the worst severity it reached. **Resolved** takes the place of **Firing for**: when the
incident ended, or empty while it fires. **Status** tells how an incident ended: **Recovered**, **Resolved manually**, **Paused** (its alert rule was paused) or **Closed** (the rule was removed, Notifications were turned off, or Grafana lost the alert). The search box (**Search alerts or #123**) narrows the list as you type, by the name of the model or the entity; type `#123` or `123` and press Enter to open that incident's drawer instead (`alerts?incident=123` does the same; an unknown number says so). The filters above the list are **Team** (the choice the other lists share), **Severity**
(**Sev0** to **Sev4**), **Model** and **Entity**. `alerts?model=<model ID>` and `&entity=<entity name>` open the page filtered, as the **Alerts** tab of a model's page and the alerts of a commitment do. Select a row to open the [alert's drawer](#the-alert-drawer).

**History** shows 50 incidents at a time (see [Pages](#pages)).

**Open cards** (`?tab=open-cards`) lists every card still open in a channel, one row per card: the entity, its model,
the team and channel, the role the card shows (Owner, Acts on or Follows), since when the alert fired and the last
update. The state bar at the left is the card's state. Use it to find a card left open, for example for an alert that
no longer fires. The filter row is the Firing and History views': the search (entity, model and team name), **Tenant**, **Team** (the cards of the models the team owns or acts on) and **Filters** with **Model** (`?model=`) inside, then **Clear**. A click on a row opens the alert's
drawer (`?card=`) with **Mute** and **Resolve**, with the same rights as the card's links: members of a team that acts
on the alert and Grafana Admins mute it, the admins of such a team and Grafana Admins resolve it. A card only a following
team has can't be handled here. When no card is open, the view says "No open cards".

An open "Grafana can't read Azure" card is a row too, one per team and channel it was posted to. Its title ("Can't read
Azure", with the datasource's name when there are several) and the cause ("Grafana can't sign in to Azure") take the
place of the entity and the model, and the role is **Owner** for a team that owns a model (empty when no owner could
receive the card and every team with a chat got it). The **Team** filter keeps it by its own team, a chosen **Model**
hides it, and the search also matches the cause. A click opens a drawer with the **Cause** box and the card's timeline
(the post, and "Reads again after 12 min" once it closed; **Updated** when the card was open again). There is nothing to mute or resolve: the card closes when
the reads work again.

An Azure Monitor model that you set to Grafana alerts isn't listed on **Firing**: its row counts its unhealthy
entities.

### The alert drawer

A click on a row of **Firing** or **History** opens the alert's drawer over the list. Its title is the alert, with its
severity and its status (**Firing**, **Muted**, **Ack** (acknowledged in Azure), **Recovered**, **Resolved manually**, **Paused** or **Closed**, the same badge as in the list). Under
the title are the commitment, the health model (opens the [model's page](#the-model-page)) and **Open model** (the
dashboard). For an Azure alert there is **Acknowledge**. The **Timeline** box below lists what happened to the alert,
see [Alert timeline](notifications/alert-timeline.md). A row of **History** shows the timeline and no **Handle** box.

When the alert has an open card, the **Handle** box acts on it:

1. Choose **Mute** or **Resolve**. A line under the choice says what it does.
2. For **Mute**, pick how long: 1h, 4h, 24h or Until it recovers.
3. Optional: give a reason, up to 200 characters. A mute's reason is on the card. A resolve's reason is on the card and
   in the thread.
4. Select **Mute** or **Resolve**.

**Mute** stops notifications for the alert in every team that got its card, the copies of the teams that follow it
included. The card stays open and says it's muted. A mute a team set before stays as it is, and **Mute** sets the rest.
When every team has it muted, the drawer shows "Muted until … by …" and **Unmute**. When only some do, it shows "Muted
for 1 of 2 teams", **Mute the rest** and **Unmute**. **Resolve** closes the card for every team that got it, the copies
included, and each thread says "Resolved by <login>: <reason>". If the alert still fires, its next notification posts
a new card.

Members of a team that owns the model or acts on the alert's entity and Grafana Admins mute. Admins of such a team and Grafana Admins resolve.
For anyone else the options are disabled, and their tooltips say who can. An alert that only teams following it got has no **Handle** box.

The card's **Mute** and **Resolve** buttons open this drawer with that option chosen (`alerts?handle=<card>&option=mute`).

## Models page

In the menu, **Models** lists every model, the worst state first, in the same rows as **Commitments**: state, the 24 h
strip. The filters **Tenant** (with two or more tenants), **Team**,
**Type** and **State** are at the right, above the list, and work as on **Commitments** (Grafana remembers your **Team**).
A click on a row opens the [model's page](#the-model-page); **Back** returns to the list. The team drawer on
the **Teams** tab works the same way: a click on a team's row opens it. To find the models that have no owner, choose
**No owner** under **Team**, then open the model's **Settings** tab and choose the team under **Owner** in the **Notifications** box and select **Save** (team
admins).

## Search

On **Commitments**, **Models**, **Alerts** and **Maintenance** a search box sits at the left of the filter row, after the view switch. Its text narrows the list as you type, whatever its case, together with the filters: **Commitments** and **Models** by the model's name, **Alerts** by the name of the model or the entity, **Maintenance** by a window's name, its reason, and the names of its models and entities. The text is `?q=` in the address, so a link carries it, and **Clear** empties it.

## Sort a list

Every list sorts on its column names: **Commitments**, **Models**, **Firing**, **History**, **Open cards**, **Maintenance**,
the **Teams** and **Tenants** tabs, **Diagnostics**, and the lists on a model's page (its commitments, maintenance
windows and alerts). Select a column name to sort by it, again to reverse it, a third time to go back to the list's own
order (worst state first, newest first). An arrow marks the column. Columns that hold no value to sort by, such as the
24 h strip, are plain text. A cell with nothing in it goes last, in either direction. A page keeps its sort in the address
(`?sort=model`, `?sort=-fired`), so a link carries it; the lists in a drawer don't.

## Tenants and the Tenant filter

A tenant is where a model lives: an Azure tenant, or what a custom model's file names with `tenant`. A custom model without one is in
**Default**. When your models are in two or more tenants, Default counted, the pages show them:

- **Commitments**, **Models**, **Alerts** and **Maintenance** have a **Tenant** filter as the first of the filters. One choice holds
  on all four pages, and Grafana remembers it for you. **Clear** puts it back to all tenants.
- A model's row says "owner · tenant" on its second line, and the **Alerts** list says the tenant under the model's name.
- The model page and the alert drawer have the tenant as a grey badge in the title row, after the owner or the status. Hover
  it for the word Tenant; for an Azure Monitor health model the hint also has its subscription.
- The Teams card and the email have the tenant among the details: on a card that no longer fires it is hidden with them.

With one tenant, none of this shows. A tenant's name is the one you gave it on [**Settings** > **Tenants**](#tenants-tab), else the name Azure
has for it, else its key shortened.

## Pages

The lists that grow show 50 rows at a time: **Models** (**Commitments**, **All** and **Favorites**), **Alerts**, **History** and the
**Teams** tab. With more rows, page buttons appear under the list. The page is in the address (`?page=2`), so a link
opens it. Changing a filter, selecting **Clear** or switching tabs goes back to page 1, and a page that no longer exists
shows the last one. **Commitments**, **Firing**, **Scheduled** and **Resource types** show every row.

## Teams tab

The **Teams** tab of the **Settings** page (the first tab) lists every Grafana team in rows like the models': its
**Channel** (**Teams channel**, **Workflow link**, **Contact point**, or **No channel** in a warning color), the models
it **Owns**, the models it acts on or follows (how many) and its **Last change**. A click on a row opens the team's
settings in a drawer beside the list. The team's name opens **Models** with **Team** set to that team. A link to a team
(from a model's **Owner** box, a card's **Mute** link or the plugin's **Database** tab) opens this tab with its drawer
(`settings?team=<id>`), and **Back** returns to where you were.

The drawer's **Notifications** box holds **Email the members**, **Email** (the addresses), the **Teams channel**, the **Workflow link**, the **Slack channel**, the **Contact point** and the **Default models**: an ordered list (add a model, move it with the arrows, remove it) that the team's dashboards list first; the first is what they open on. How the images
come is a plugin setting ([Images tab](settings.md#the-settings)).

## Tenants tab

The **Tenants** tab of the **Settings** page (`settings?tab=tenants`) has a row for each tenant your models are in, Default
included. A row shows the tenant's key (an Azure tenant ID is shortened) and **Your name**. It also shows the number of
**Models**, the **Datasources** that list them and the **Last change**. When Azure names a tenant, a **Name in Azure** column
shows it. Admins select the pencil to name a tenant, and an
empty name removes it. Everyone else reads. If someone else changed a name since you opened the page, the save is refused and the page
shows who changed it.

## Overview

The overview is the dashboard **Health model**, in the folder **AzX Health Models**. The plugin's dashboards
are read-only, because the plugin updates them. To change one, save a copy, or use the
[library panels](#build-your-own-dashboard) in your own dashboard. At the top you pick the
datasource and the model. The time range applies to everything on the page.

### Graph view

The **Graph** tab shows the model as a graph. The root entity is at the top. Commitments sit on the row below it.

Each card shows one entity:

- its icon and name;
- its health state, as a colored badge;
- its impact, as a circled arrow pointing down: one arrow for Limited, two for Suppressed;
- its health objective as "achieved / objective %", in red when it's missed;
- a warning badge with the number of its signals that are Degraded or Unhealthy;
- a bell badge with its incidents in the time range (the same count as the Alerts page's History), red while any is active;
- a small circled exclamation mark when the entity is Unknown and one of its signals, or its Resource Health, returned an error. An Unknown entity with the mark could not be evaluated; one without it is still waiting for its first evaluation. Hover over the mark for the first error, shortened. The alert image draws the same mark.

The lines from a parent to its children take the child's color. A dashed line links two commitments, where one
depends on the other. Where two lines cross, the horizontal one hops over the other with a small arc, so a crossing
never reads as a junction.

A child's **impact** shows on its line too. A **Limited** child (its Unhealthy reaches the parent as Degraded) has a line with long dashes and a small "Limited" label beside it, just above the child. A **Suppressed** child (it passes nothing to the parent) has the same line, faded, labeled "Suppressed". A label is left out when the line has no room for it beside the card. A card folded with the entity it nests shows the nesting entity's impact. The entity's details list the impact next to its state when it is not Standard.

The graph starts fitted to its panel, centered. Cards keep their natural size: a small graph is not enlarged, and only a
graph too big for the panel shrinks to fit. To draw the cards at another size, pick a fixed **Zoom** in the panel's
options. To move around, drag the graph. To zoom, hold Ctrl (⌘ on a Mac)
and use the mouse wheel, or pinch. The toolbar zooms and goes back to the starting view.

Select a card to open the entity's details next to the graph. An entity that nests other entities has a heart icon. Its details
link to their Graph and Timeline views.

### Timeline view

The **Timeline** tab shows each entity's state over the time range, as colored bars. Entities sit under their
parents, and you can collapse a branch. A shared child shows under each of its parents. Select a name to open the
entity's details.

A row that nests another model's entity has an arrow and starts closed. Select the arrow to open it. The nested
entity's **Signals** and **Dependencies** show under the row, each signal as a bar of its states. Each click opens one
level, and there is no limit on the levels.

A dependency inside an opened row has an arrow too, even when it has no signals and no dependencies of its own: that is
only known once it is read. Opening it then shows "No signals or dependencies". A row that nests an entity already open
above it has no arrow.

The same arrows are in the **Timeline** tab of the entity details. Opening reads the nested entity's history once, and
closing and opening again reads nothing more. A Refresh keeps the rows you opened and reads them again. Picking
another entity or changing the time range closes them.

In the panel's options, **Display** is **Continuous** (the bars above) or **Daily status**. **Daily status** shows one row per
entity and one cell per day, in the color of the day's worst state: a single Unhealthy minute makes the day red. A
wrench marks a day with maintenance. Hover a cell to see the date and the time
Degraded, Unhealthy, Unknown and in maintenance. Select anywhere in a row to pick the entity. A day runs from
midnight to midnight in the dashboard's time zone, so the first and the last day of the range are partial.

**Rows** is **Commitments** or **Chosen entities** (a comma-separated list of entity names, up to 50; a multi-value
variable such as `${entities}` works).

### Data annotations on entities

A data annotation is a note on an entity: a deploy, an incident or a change someone recorded. The overview shows
each one as a diamond on its entity's row in the Timeline view. Hover over a diamond to read it. The entity view
shows them as markers on its timelines and in its **Data annotations** tab. The entity details pane shows them too, see [Entity details](#entity-details).

- **Azure Monitor health models:** Azure keeps them on the entity. The description is the text, and the
  details are the tags. The plugin reads the last 30 days, because Azure refuses an older start time. The plugin
  keeps what it read for 2 minutes, so a new data annotation can take that long to show.
- **Custom health models:** they are Grafana annotations with the tags `azx-model` and `azx-entity`. See
  [Add data annotations to an entity](health-models/custom/README.md#add-data-annotations-to-an-entity).

To add one from a pipeline, see [Add a data annotation from a pipeline](health-models/azure.md#add-a-data-annotation-from-a-pipeline)
and the custom models' page above.

The dashboards have an annotation query called **Health model annotations**. Switch it off at the top of the
dashboard to hide them. To use them on another dashboard, add an annotation query on the **AzX Health Models**
datasource with the query type **Annotations**.

### Alerts and commitments

Next to the Graph and Timeline tabs, the **Alerts**, **Commitments** and **Maintenance** tabs hold a table each:

- **Commitments** lists each commitment with its health objective and the share of the time range it achieved.
- **Alerts** lists the alerts the model raised in the time range. For a custom health model, an alert is each
  change of an entity into Degraded or Unhealthy.

## Entity details

When you select an entity in the graph, its details open in a pane, like the entity pane in the Azure portal.

- **Entity details**: the name, type, state, impact, tags and links.
- **Signals**: each signal's state and latest value, when it was last evaluated, and the error it returned, if any. The Resource Health signal has the same columns.
- **History**: the entity's state over the time range, then its signals and its children, each in its own group.
  Its data annotations show as diamonds on the entity's bar, and the **Data annotations** tab lists them with their
  time, text and tags, newest first. The tab shows how many there are.

The pane has its own time picker. It changes the dashboard's time range too. Select **Open in dashboard** to pick the entity on the dashboard.

## The Health model dashboard

One dashboard, **Health model**, shows a model and each of its entities. The pickers are **Health model** and **View as**;
the entity has no picker.

**Health model** lists every model, each once: your own default (when you look as **My teams**), the default models of
the teams you look as, your favorites, the other models that aren't nested by name, then the nested ones named
"<name> · in <model>" (or "· in N models" for a model nested in several). The model in the address is always selected.

**View as** is **My teams** (the default models of all your teams, merged: the teams by name, each team's models in its
own order) or one team (Grafana Admins can pick any team). It is in the address, and your last choice is remembered.
With no model in the address the dashboard opens on the first model of the list.

The time range is the dashboard's; annotation bands mark the model's maintenance windows and incidents on the
timelines.

**Entity All** is the model. The graph shows every nested entity open (as far as the **Nesting depth** setting allows), each nested entity's group on a faint frame. A model nested in several places is open once; the entity with the full copy has a **Shared** mark, the other places are one card with a **Nested** mark, and a click on it picks the entity with the full copy. It opens fitted; drag to pan, Ctrl or Cmd and the wheel to zoom, and the
buttons zoom, fit and show the actual size. The magnifier button finds an entity by name: type part of it, in any case, and the
cards that match are listed with the model of a nested one; Enter or a click picks the card and brings it into view. A click on a card picks the entity (so does the search); the root card is the model, so it
returns to All, and so does the **×** (**Back to the model**) in the entity's header. A press on the empty background only drags the view. The picked view eases for about a third
of a second: the graph zooms to at least the size the model page's graph shows its cards at and centers the card,
keeps a larger zoom, and the zoom buttons ease too (with reduced motion on they jump). Once you have set the zoom
yourself (the buttons, the wheel or a drag), it stays: a pick only moves the view to the card when the card isn't fully
in view, and so does going back to All, until you press **Reset zoom** (the same button as **Fit to panel**, blue while
your zoom is set), or choose another model. A refresh keeps your view. The graph is one panel in both
states. Under the graph:

| Tab         | What it shows                                                                                        |
| ----------- | ---------------------------------------------------------------------------------------------------- |
| Timeline    | Every entity's state over time, under its parents.                                                   |
| Commitments | The commitments' daily status, and their objectives: achieved over the objective, red when below it. |
| Incidents   | The incidents per day by severity, and the incidents (a click on the time opens the alert's drawer). |

**One entity**: the graph stays on top, with the entity's card ringed and its dependencies and path to the root at full
strength. The entity is in the address (`var-entity=`, a hidden variable), so a link to an entity opens the dashboard on it, and
the nested entities are picked in the graph too. Picking one keeps the model you opened. Under the graph the entity is one tile, the same one the model page's **Graph** tab shows. At the top are the entity's icon, name and state, with the buttons **Schedule maintenance**, **Azure resource**, for a nested entity **Open its model**, and **×** at the right. Its facts have fixed places under them: objective, incidents, impact, dependencies
configuration, resource type, Azure resource and tags. Then the tabs, inside the tile, and the picked tab's content fills the rest. The tab is in the address (`entityTab=signals`), so a link opens a tab, and it stays while you pick the next entity. A tab shows only where the entity has it:

| Tab              | What it shows                                                                                                                                  |
| ---------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| Timeline         | The entity, its signals (each a chart) and its dependencies, each a bar of its states.                                                         |
| Signals          | A row per signal: type, state, thresholds, result, when it was last evaluated and an icon to its query in Explore; an error wraps in full under its row. A narrow tile scrolls sideways. |
| Incidents        | The incidents of the entity.                                                                                                                   |
| Data annotations | The entity's data annotations (where the model's source keeps them: Azure, custom models).                                                     |
| Resource Health  | Events of the entity's Azure resource (Azure only; not for an entity that references a nested entity, or a resource type Azure doesn't cover). |

For Azure Monitor health models the header links to the entity's resource in the Azure portal, and the Signals tab
links each signal to its query in Explore, when you set the Azure Monitor datasource in the AzX Health Models
datasource's settings. A Log Analytics signal opens its KQL on its workspace. A metric signal opens its metric,
aggregation and time grain on its resource. A dimension filter carries over only in the form `Name eq 'value'`; the
link says when it leaves others out. Prometheus signals have no link, because the Azure Monitor datasource has no
PromQL.

## Signal details

In the Signals tab, hover over a signal's name to see how it's evaluated: its query, time grain and refresh
interval. A signal that couldn't be evaluated shows the error text as its source returned it, in full, in the **Error** column, and **Last evaluated** says when the source last reported. Azure retries a failing signal with a growing gap, so the time can be much older than the refresh interval.

## Build your own dashboard

The plugin installs three library panels in the folder **AzX Health Models**, the views that only it draws. Find them
under **Dashboards** > **Library panels** and add them to your own dashboards.

| Library panel             | Shows                                                                                                                                                                  | Query behind it |
| ------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------- |
| Health model graph        | The model's entities and how their health rolls up. A click opens a quick look of the entity: its details, its state over the time range as one strip and its signals. | `graph`         |
| Health model timeline     | Every entity's health state over the time range, under its parents. A click opens the entity.                                                                          | `modelTimeline` |
| Health model daily status | Each commitment's worst state per day. A wrench marks maintenance days.                                                                                                | `dailyStatus`   |

To add one:

1. Add two variables to your dashboard. Name one `ds`, of type **Data source**, for **AzX Health Models**. Name the
   other `model`, of type **Query**, on `${ds}`, with the query type **Variable: models** and sorting off.
2. In edit mode, select **Add** > **Import from library** and pick the panel.

Without `ds` the panel says it can't find the datasource `${ds}`. A `model` that is empty or unknown shows no data.
The panels' links open the Health model dashboard with the same datasource, model and time range.

To build a panel yourself, add a **Health Graph** panel and use the query in the table. For the timeline, set **View**
to **Timeline**. For the daily status, set **View** to **Timeline** and **Display** to **Daily status**. To show other
entities than the commitments, set **Rows** to **Chosen entities** in the panel and list their names. The query editor
has no field for this; the query's JSON takes the list as `entities`.

### Tables

Build the tables with Grafana's **Table** panel. Each query below runs on the datasource `${ds}`.

- **Commitments:** state, health objective and achieved uptime of the model's commitments. It needs `modelId`.

  ```json
  { "refId": "A", "queryType": "commitments", "modelId": "${model}" }
  ```

- **Every model:** a row per model of the datasource with its state, commitments and alerts. It needs only `ds`. Add
  both queries to one panel and a **Join by field** transformation on `id`.

  ```json
  { "refId": "A", "queryType": "modelStatus" }
  { "refId": "B", "queryType": "modelObjectives" }
  ```

To open a model's dashboard from its name, add a data link to the `Model` column with the URL
`/d/azxmod-healthmodels-model/health-model?var-ds=${ds}&var-model=${__data.fields.id:percentencode}`.

If you change a library panel, the change shows in every dashboard that uses it. A plugin update that changes the
panel replaces your change. The panels work on dynamic (v2) dashboards and on classic ones. A v2 dashboard refers to
one by its UID and name:

```json
"panel-1": {
  "kind": "LibraryPanel",
  "spec": { "id": 1, "title": "Health model", "libraryPanel": { "uid": "azxmod-healthmodels-graph", "name": "Health model graph" } }
}
```

## Link a native panel to an entity

The queries **Entity timeline** and **Model timeline** carry each row's entity ID as the label `entity` on the `State`
field. In a State timeline or Status history panel, a data link reads it as `${__field.labels.entity}`. To open the
entity on the dashboard from a row, add a data link to the panel's **Data links** with this URL:

```
/d/azxmod-healthmodels-model/health-model?var-ds=${ds}&var-model=${model}&var-entity=${__field.labels.entity}&${__url_time_range}
```

The row's name is still its display name. On **Entity timeline**, every row of the entity (its signals, **Signals**,
**Dependencies**) carries the entity's own ID, and each child row its child's.

## Time ranges and history

- Every view shows the dashboard's time range.
- How far back the history goes depends on the source:

  | Source                      | History                                                                                                                       |
  | --------------------------- | ----------------------------------------------------------------------------------------------------------------------------- |
  | Azure Monitor health models | 30 days. Azure refuses an older start time.                                                                                   |
  | Custom health models        | As long as Grafana keeps its annotations, no limit unless you set one. See [History](health-models/custom/README.md#history). |

- Alerts (the open and the resolved ones) look back 30 days, or the source's retention when that is shorter, for
  every source. The timelines follow the range you pick, within the source's history.
- When the range starts before the source's history (by more than 1% of the range and an hour), the timelines draw that part as a gray hatched band marked "No
  history", and the panel's info icon says "History goes back 30 days: nothing before 3 Oct". The quick ranges are
  Grafana's usual ones, so a 90-day range is allowed; the band shows what is missing.
