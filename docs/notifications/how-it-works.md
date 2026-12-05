# How notifications work

When a commitment turns Degraded or Unhealthy, AzX Health Models tells the teams that own it with a card: the state,
what's wrong and the health model's graph around the commitment. This page explains the path from an alert to a card,
for everyone who sets up or reads the cards.

## Follow an alert to a card

An alert, from Azure or from Grafana, becomes a card, and the card goes to the channel of each team that should know:

| Step | What happens | Read more |
| ---- | ------------ | --------- |
| Alert | Azure raises it, or the plugin does | [Choose the alerts source](alerts-source.md) |
| Card | One card per commitment, updated in place | [Microsoft Teams](ms-teams.md) |
| Teams | The owner, the assigned teams and the followers get it | [Teams and owners](owners.md) |
| Channel | Teams, Slack, email, or another tool through a contact point | [Microsoft Teams](ms-teams.md), [Slack](slack.md), [Email](email.md), [Contact points](contact-points.md) |
| History | What happened to an alert, from fired to closed | [Alert timeline](../alerts/alert-timeline.md) |
| Quiet | Mute a card, acknowledge the Azure alert, hold cards back for planned work | [Mute and acknowledge](../alerts/mute-acknowledge-resolve.md), [Schedule maintenance](../alerts/maintenance.md) |

The steps in detail:

1. A health model raises an alert.
   - For an Azure Monitor health model with **Azure alerts** (the default), Azure raises an Azure Monitor alert. You
     configure alerts on the entities in Azure.
   - For an Azure Monitor health model with **Grafana alerts**, and for every custom health model, the plugin raises
     an alert when an entity that defines alerts turns Degraded or Unhealthy. See [Choose the alerts source](alerts-source.md).
2. Grafana's alert rules **Health model alert** (one for each source of health models: Azure Monitor, custom) read the alerts every check interval, 30 seconds by default. A source that can't be read holds back only its own alerts.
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
See **Reopen within** in the [settings reference](../reference/settings.md#flapping-cooldown).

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
- A card that someone resolved manually, or that was closed for a reason such as a paused rule, isn't continued this way.

## Set up alert cards

1. Make sure Grafana lets the plugin manage its own service account. See
   [Prepare Grafana](../install/your-own-grafana.md#prepare-grafana).
2. Choose how cards reach Teams, and set it up. See [the Teams app runbook](../../teams-app/README.md).
3. For the graph image on the cards, set up image storage. The plugin draws the image itself. See
   [Graph images](graph-images.md).
4. Set up the teams: each team's channel, then a model's owner and subscriptions. See [Teams and owners](owners.md).

The plugin creates its alert rules in the folder **AzX Health Models** the first time you open a page of the plugin.

## Choose what's posted

| You want to | Do this |
| --- | --- |
| Post only some entities' alerts | Define alerts on those entities only: in Azure, in the entity's alert configuration, or in a custom model's file, in the entity's `alerts:`. An entity without alerts never alerts, whoever raises the alerts. |
| Stop a model's cards, for example while it's in development | Turn **Post alert cards** off in the model's settings. Its open cards close as "Notifications turned off", not as recovered. Every model starts with **Post alert cards** on. |
| Quiet one commitment for a while | Select **Mute** on its card. See [Mute and acknowledge](../alerts/mute-acknowledge-resolve.md). |
| Hold back the cards of planned work on one or more models or entities | Schedule a maintenance window. See [Schedule maintenance](../alerts/maintenance.md). |

**Post alert cards** only stops Grafana's cards. Azure still raises its alerts and runs their action groups.

## Know a model's notification settings

Each model has its own settings, on its page: select its row on **Models**, then the **Settings** tab,  Everyone can read them. The owner's team admins and Grafana Admins change them.

| Setting | Default | What it does |
| --- | --- | --- |
| **Post alert cards** | on | Off: none of the model's alerts fires, so nothing is posted, and its open cards close as "Notifications turned off", not as recovered. It doesn't depend on the owner; without one, only a Grafana Admin changes it. |
| **Alerts source** | Azure alerts | Azure Monitor health models only: who raises the alerts. See [Choose the alerts source](alerts-source.md). |

The page also shows the model's owner and teams, why its cards are or aren't posted, and its maintenance windows.
