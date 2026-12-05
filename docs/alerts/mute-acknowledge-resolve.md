# Mute, acknowledge and resolve an alert

Quiet an alert's card for a while, tell Azure someone is on it, or close a card yourself. This page is for the members
and admins of the teams that get the cards.

## Mute an alert

1. On the card, open the menu next to **Acknowledge** (or **Alert in Azure**) and select **Mute**.
2. Grafana opens the alert's drawer on the **Alerts** page with **Mute** chosen.
3. Select how long: 1h, 4h, 24h or Until it recovers.
4. (Optional) Enter a reason, up to 200 characters.
5. Select **Mute**.

You can also open the drawer from **Alerts**: select the alert's row. The **Handle** box is above the timeline.

![An alert's drawer with the Handle box: Mute or Resolve, how long, an optional reason, and the timeline under it](../../plugin/src/img/screenshots/alerts.jpg)

A mute from the drawer covers the alert's card in every team that got it, including the copies of the teams that follow
it. The team's settings (**Teams**) mute a single team's card, for example the card of a commitment that has recovered.

While a commitment is muted:

- no new card is posted for it in the team's channel, and no thread lines are added;
- its open card still updates, and says "Muted until 14:00 by …" in each reader's own time;
- the card's **Mute** becomes **Unmute**, which opens the same drawer.

When the mute ends, an alert that still fires is posted then.

| You picked | The mute ends |
| --- | --- |
| Until it recovers | When the card recovers, or when it's closed with **Resolve** or removed. |
| A time | At that time, even after a recovery. A new incident in that time posts no card. |

For planned work on a model or an entity, [schedule maintenance](maintenance.md) instead.

An owner's active mutes are listed in its team settings (**Teams**). The **Configuration** page lists
every active mute, each with an **Unmute** button.

Mutes are kept in the plugin's state, so they survive a restart. With the Workflow link the card can't change, but muting
still stops new posts.

When some teams have muted the alert and others haven't, the drawer shows "Muted for 1 of 2 teams", **Mute the rest**
and **Unmute**.

## Resolve an alert

Resolve closes the alert's card for every team that got it, the copies included. Use it for a card that stays open,
for example after the alert's rule changed.

1. On the **Alerts** page, select the alert's row. The alert's drawer opens.
2. In the **Handle** box, select **Resolve**.
3. (Optional) Enter a reason, up to 200 characters. The card and its thread show it.
4. Select **Resolve**.

Each thread says "Resolved by <login>: <reason>". If the alert still fires, its next notification posts a new card.
The card's **Resolve** link opens the same drawer with **Resolve** selected. For a card the plugin lost, see
[Close a card left open](../notifications/troubleshooting.md#close-a-card-left-open).

## Acknowledge an Azure alert

1. On the card, select **Acknowledge**.
2. Grafana opens the **Acknowledge** page with the alert.
3. Select **Acknowledge in Azure**. The plugin sets the Azure alert to Acknowledged.

The card then shows the badge **Ack** (hover: "Acknowledged in Azure"), and the thread gets a line. Acknowledging in the Azure portal does
the same.

The plugin only acknowledges alerts of models the datasource can read. It never closes or reopens an alert. Its
identity needs the **Health Models Alert Acknowledger** role; see
[Azure permissions](../reference/azure-permissions.md#acknowledge-alerts-optional). Without it, the page says why.

## Know who can do what

| Who | Can |
| --- | --- |
| Everyone (Viewer) | Use the dashboards and the graph, and open the card's links and pages. |
| A team's members | Also mute and unmute the team's cards, mute and unmute an alert for every team that got its card (from the alert's drawer, if their team owns the model or acts on the alert's entity), and acknowledge the Azure alerts of the models the team owns or acts on. The members of a team that only follows the alert can't mute it for the others. |
| A team's admins | Also resolve an alert for every team that got its card, if their team is Owner or Assigned for it. |
| Editor | Also acknowledge any Azure alert the datasource can read, and silence alerts in Grafana. |
| Admin | Also mute any card, and change the plugin's settings and the datasource's sign-in to Azure. |

Owners and their members are Grafana teams. See [Teams and owners](../notifications/owners.md).

The person who mutes or acknowledges needs to reach Grafana from their browser.

## Use Grafana silences

Grafana's own silences still work, under **Alerting** > **Silences**. They match the alerts' labels. Mute is
simpler: it needs no labels, and the card stays up to date.
