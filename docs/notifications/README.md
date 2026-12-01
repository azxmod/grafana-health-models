# Notifications

When a commitment turns Degraded or Unhealthy, the AzX Health Models app plugin tells the teams that own it. The
notification is a card with the state, what's wrong and the health model's graph around the commitment. When the
commitment recovers, the card says so.

## How notifications work

An alert, from Azure or from Grafana, becomes a card, and the card goes to the channel of each team that should know:

| Step | What happens | Read more |
| ---- | ------------ | --------- |
| Alert | Azure raises it, or the plugin does | [Choose the alerts source](alerts-source.md) |
| Card | One card per commitment, updated in place | [Microsoft Teams cards](ms-teams.md) |
| Teams | The owner, the assigned teams and the followers get it | [Who gets a card](who-gets-a-card.md), [Teams and owners](owners.md) |
| Channel | Teams, Slack, email, or another tool through a contact point | [Teams app runbook](../../teams-app/README.md), [Slack cards](slack.md), [Email](email.md), [Other channels](other-channels.md) |
| History | What happened to an alert, from fired to closed | [Alert timeline](alert-timeline.md) |
| Quiet | Mute a card, acknowledge the Azure alert, hold cards back for planned work | [Mute and acknowledge](mute-and-acknowledge.md), [Schedule maintenance](maintenance.md) |

The steps in detail:

1. A health model raises an alert.
   - For an Azure Monitor health model with **Azure alerts** (the default), Azure raises an Azure Monitor alert. You
     configure alerts on the entities in Azure.
   - For an Azure Monitor health model with **Grafana alerts**, and for every custom health model, the plugin raises
     an alert when an entity that defines alerts turns Degraded or Unhealthy. See [Choose the alerts source](alerts-source.md).
2. Grafana's alert rule **Health model alert** reads the alerts every check interval, 30 seconds by default.
3. Grafana groups them: one card per commitment.
4. The plugin draws the card, with an image of the graph, and posts it to the channel of each team that owns the
   commitment.
5. When the alert resolves, the card shows that the commitment recovered. When it stops for another reason (Grafana
   paused or removed the alert rule, or the alert is gone from Grafana), the card closes with that reason instead,
   because the commitment may still fail.

An Azure alert reaches Grafana about a minute after Azure raises it.

Don't also send the Azure alerts to the same Teams channel through an Azure action group. Every change would arrive
twice.

## When an alert gets worse

An entity that turns from Degraded to Unhealthy stays one alert for you: one card, one thread and one timeline.
Under the hood, a second alert fires. The card always shows the worst open alert.

| Alerts source | Degraded to Unhealthy | Unhealthy back to Degraded |
| --- | --- | --- |
| **Grafana alerts** and custom models | The plugin resolves the Degraded alert and fires an Unhealthy one. The card shows Unhealthy and its severity. | The plugin resolves the Unhealthy alert and fires a Degraded one. The card shows Degraded and its severity. |
| **Azure alerts** | Azure fires the entity's Unhealthy alert. Its Degraded alert stays open. The card shows Unhealthy. | Azure keeps both alerts open until the entity is Healthy, so the card still shows Unhealthy. |

A thread line and a timeline row say when the state changed. The card closes when the entity is Healthy again.

In the alert drawer, the title shows the severity now. Each timeline row shows the state and severity at that time.

## When an alert flaps

An alert that fires again soon after its card recovered is the same incident, not a new one. The cooldown is 10
minutes. To change it, set `reopenWithin` in minutes, provisioned from `GRAFANA_REOPEN_WITHIN`; `0` turns the rule off.
See the [settings reference](../settings.md#flapping-cooldown).

| When the alert fires again | What happens |
| --- | --- |
| Within the cooldown of the card recovering | The same card goes back to firing, in place. It keeps its thread and its incident number and shows a **Flapping · 2×** badge. |
| After the cooldown | A new incident: a new card, a new thread and the next number. |

- The thread gets two lines only. The first is at the first time the alert fires again: "Checkout  Flapping: fired
  again 2 min after recovering". The second is when the entity has stayed healthy for the whole cooldown: "Checkout
  Recovered after flapping 3 times in 12 min". Further flaps and the recoveries in between add no line.
- The timeline has a **Flapping** row for every flap and a **Healthy** row for every recovery.
- A flap mentions nobody again, whatever the team's mention rules say.
- A mute "until it recovers" lasts until the flapping is over, so the team that muted gets neither line.
- A card that someone resolved manually, or that was closed for a reason such as a paused rule, is not continued this way.

## Set up alert cards

1. Make sure Grafana lets the plugin manage its own service account. See
   [Prepare Grafana](../settings.md#let-the-plugin-manage-its-service-account).
2. Choose how cards reach Teams, and set it up. See [the Teams app runbook](../../teams-app/README.md).
3. For the graph image on the cards, set up image storage. The plugin draws the image itself. See
   [Graph images](../hosting/rendering.md).
4. Set up the teams: each team's channel, then a model's owner and subscriptions. See [Teams and owners](owners.md).

The plugin creates its alert rules in the folder **AzX Health Models** the first time you open a page of the plugin.

## Choose what's posted

| You want to | Do this |
| --- | --- |
| Post only some entities' alerts | Define alerts on those entities only: in Azure, in the entity's alert configuration, or in a custom model's file, in the entity's `alerts:`. An entity without alerts never alerts, whoever raises the alerts. |
| Stop a model's cards, for example while it is in development | Turn **Post alert cards** off in the model's settings. Its open cards close as "Notifications turned off", not as recovered. Every model starts with **Post alert cards** on. |
| Quiet one commitment for a while | Select **Mute** on its card. See [Mute and acknowledge](mute-and-acknowledge.md). |
| Hold back the cards of planned work on one or more models or entities | Schedule a maintenance window. See [Schedule maintenance](maintenance.md). |

**Post alert cards** only stops Grafana's cards. Azure still raises its alerts and runs their action groups.

## Change a model's settings

Each model has its own settings, on its page: select its row on **Models**, then the **Settings** tab, or on its
overview dashboard. Everyone can read them. The owner's team admins and Grafana Admins change them.

| Setting | Default | What it does |
| --- | --- | --- |
| **Post alert cards** | on | Off: none of the model's alerts fires, so nothing is posted, and its open cards close as "Notifications turned off", not as recovered. It doesn't depend on the owner; without one, only a Grafana Admin changes it. |
| **Alerts source** | Azure alerts | Azure Monitor health models only: who raises the alerts. See [Choose the alerts source](alerts-source.md). |

The page also shows the model's owner and teams, why its cards are or aren't posted, and its maintenance windows.

## Change the plugin settings

The plugin's settings are on Grafana's plugin page: **Administration** > **Plugins and data** > **Plugins** >
**AzX Health Models**. Users with access to the plugin can read them. Secrets (the Teams bot's secret, the Workflow
link, the storage key) are only shown as set. A deployment that provisions the settings shows them read-only.

| Setting | Default | What it does |
| --- | --- | --- |
| **Draw images** (**Images** tab) | on | Off posts the cards without the graph image. |

These settings belong to the datasource. You find them on the datasource's page, for Admins only:

| Setting | Default | What it does |
| --- | --- | --- |
| **Check Azure every** | 30 s | How often the alert rules read the alerts. You can pick 10 s, 30 s, 1 min or 5 min. |
| **Azure Monitor datasource** | none | Links each signal to its query in Explore. |

## Why no card was posted

Start with the model's **Settings** tab: is **Post alert cards** off? The **Diagnostics** page names an alerting entity that no team receives, and lists the models without an owner and the
teams without a channel. A commitment you muted with **Mute** isn't shown there, because a mute applies to one
commitment, not to the model. The images are on the Diagnostics page's Rendering tab.

## When Grafana can't read the models

The second rule, **Health models unreadable**, alerts when the datasource can't read the models. It posts a
card that says "Grafana can't read Azure". A short error doesn't alert, only one that lasts.

With several AzX Health Models datasources, each has its own rule and its own card. The card names the datasource
("Grafana can't read Azure (Tenant B)"), so one datasource that can't sign in doesn't hide another. When you remove a
datasource, its card closes as "Alert rule removed".

While the card is open, **Alerts** > **Open cards** lists it, one row per team and channel, and a click opens its
drawer: the cause and the [timeline](alert-timeline.md) (the post to each team, and "Reads again after 12 min" when it
closed). The drawer has no **Mute** or **Resolve**: the card closes when the reads work again.

The card has the same look as the others: a red icon and the heading, then one line for the cause, and the
error as Grafana gave it behind **Details** (the address without its scheme, so the chat doesn't make it a link):

| The error is about | The card says |
| --- | --- |
| A token or credential | Grafana can't sign in to Azure |
| A 401 or 403, or AuthorizationFailed | Grafana has no permission to read Azure |
| A timeout, DNS, a refused or reset connection, or a 5xx | Grafana can't reach Azure |
| Anything else | The heading only |

The rule keeps the alert for five minutes after the last failed read (three checks, when the check interval is
longer), so reads that fail only now and then are one outage, not a recovery and a new error each time. When Azure
access has worked for that long, the card turns into "Grafana reads Azure again after 12 min" (how long the outage
lasted) and collapses to one row.

If the error returns within 30 minutes, the same card turns red again, so access that flaps is one card, not one
per drop. Its thread says, for example, "Grafana can't sign in to Azure again" when the cause is the same, and the
new cause when it is not. The reopened card mentions no one again, because it is one incident. A mute on the card
still applies: the card is updated, but its thread stays quiet.

After 30 minutes, or after someone closed the card with Resolve, the next error is a new card. The email has the
same cause and error.

Alerts that still fire after an outage are posted late, not lost. The rule reads what's firing now.

## In this section

| Page | What you learn |
| --- | --- |
| [Microsoft Teams cards](ms-teams.md) | What a card shows and what its buttons do. |
| [Teams cards: reference](ms-teams-reference.md) | The problems a channel shows and their fixes, the limits. |
| [Choose the alerts source](alerts-source.md) | Azure alerts or Grafana alerts, and what you lose with Grafana alerts. |
| [Mute and acknowledge](mute-and-acknowledge.md) | Quiet a commitment, or acknowledge its Azure alert. |
| [Schedule maintenance](maintenance.md) | Hold back the cards of planned work on several models or entities, with a name, a start and an end. |
| [Teams and owners](owners.md) | Which Grafana team owns a model, which teams are subscribed to its entities, and who gets which card. |
| [Email](email.md) | Cards as a thread of emails the plugin sends itself, and how to set up the SMTP server. |
| [Other channels](other-channels.md) | PagerDuty, webhooks and other contact points. |

## For developers

The notifier is the package `pkg/engine/notify` (`go doc ./pkg/engine/notify` in `plugin/`), and the alert rules are
in `pkg/features/install`. Design notes: [Alerting](../design/alerting.md).
