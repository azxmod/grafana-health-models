# Read an alert's timeline

The timeline shows what happened to an alert, from the moment it fired to the moment it closed. This page is for
everyone who follows or reviews an incident. One row is one event, oldest first, with its time and who or what did it.

## Open the timeline

- On a Teams card, select **Timeline**. It's a button of its own on every card of an alert, open or resolved. On a
  resolved card, open **Details** first. The email has the same button.
- On **Alerts**, select the alert's row, in **Firing** or **History**.

![The Timeline box of an incident: the alert turning Unhealthy, the card posted to the owner team, and the incident resolved manually with a reason](../images/alerts/timeline.jpg)

The drawer's title shows the severity and the status of the alert: **Firing**, **Muted**, **Ack** (acknowledged
in Azure; the badge says so on hover), or how it ended: **Recovered**, **Resolved manually**, **Paused** or **Closed**. The same status badge is in the rows of the **Alerts** list. While the card is
open, the **Handle** box is above the timeline. A resolved alert has the timeline right after the title.

The box's header shows the span, for example `12:20 – 12:45`, or `12:20 – now` while the alert is open. A closed alert's span ends at its recovery, resolve or close.

A held notification that was released and posted is one **Posted** row, "held back, then released".

The "Grafana can't read Azure" card has a timeline too, in the drawer of its row in **Open cards**: **Can't read** with
the cause, one **Posted** row per team and channel, and **Reads again** with how long it lasted. When the error comes
back on its closed card, the card is updated in place: the next outage starts again with **Can't read** and one
**Updated** row per team and channel, in place of **Posted**. It's not in
**Firing** or **History**, which list alerts on entities.

## Find an incident by its number

Every incident has a number people can say: "check incident 123". The numbers
run on across all models: the next incident is the next number, whichever model it's in. An incident keeps its number.
The number is in:

- the drawer's title (`#123 Checkout`) and the Timeline box's header;
- the **Incident** column of the **Alerts** lists, and the Alerts table of the dashboards;
- the Teams card, as a badge next to the severity;
- the card's last thread line ("Checkout  Healthy · 26 min · #123");
- the email: the subject, a label and the text.

To open an incident by its number, type it in the search box on **Alerts** (`123` or `#123`, then Enter) or
open `alerts?incident=123`. The drawer opens, whether the incident is firing or over. A number nobody has made, or one
whose timeline was forgotten (see **Timeline kept** below), says so.

The number is made when AzX Health Models first learns of the incident, whether or not a card is posted. There are two
ways it learns. Grafana's alert rule reports the incident, and the number is made before anything decides to post
nothing (no team receives it, notifications off, a filter, a maintenance window or a mute). Or the incident is one the rule never
reported, such as an Azure alert or one from before the plugin ran, and the number is made when an alerts list is read
(the **Alerts** page, the dashboards' alerts tables). A card posted later keeps the number. An alert of the same entity
that starts within two minutes of the start of an incident already numbered is the same incident, and so is one in the
same notification as an alert that ended within two minutes before it. So is an alert that fires again within the
cooldown of its card recovering. They have the same number.

## What a row says

Each row has the time, an icon with the event's name, and a sentence. The title names the entity, so the sentence
doesn't.

| Event | What it tells |
| --- | --- |
| **Fired** | The state it fired in, as the row's name with its severity ("Degraded · Sev2") and the state's colored dot, and the cause, with the tree as it was. |
| **Unhealthy · Sev1** (the new state) | The state changed while the alert was open: the row is named after the new state with its severity and its colored dot, and says "from Degraded · Sev2", with the tree as it was. Rows without a severity show the states alone. |
| **Posted** | A card went to a team: owner, acts on or follows, and the channel. The names of the mentioned tags are listed. |
| **Cause changed** | What changed below the entity while the alert was open (an entity under it that failed, got worse or recovered), as the card's thread says it. The entities named are the ones below, not the alert's own. |
| **Acknowledged** | The Azure alert was acknowledged, with who did it when they used **Acknowledge** in Grafana. |
| **Muted**, **Unmuted** | How long, who and why ("until it recovers, by admin: deploying"). **Unmuted** says how the mute ended: it ran out, someone unmuted it, the alert recovered, or someone resolved the alert manually. |
| **Held**, **Released** | A mute or a maintenance window held a notification back, and it was posted when that ended. |
| **Resolved manually** | Someone resolved the alert manually: who and why. |
| **Delivery failed**, **Delivered** | A channel refused a card, and the first card it took after that. The row gives a short reason such as "The chat couldn't be reached". The error as it came is in the plugin's log only. |
| **Healthy** | The alert resolved and the commitment recovered: how long it was open, with the tree as it was. A resolve that Grafana lost is closed as this too, when the entity is Healthy. The row ends at the moment the entity's history says it recovered for good, not when AzX Health Models noticed, and it says "recovery noticed late". |
| **Flapping** | The alert fired again within the cooldown of its card recovering: "fired again after 2 min". It's the same incident; see [When an alert flaps](../notifications/how-it-works.md#when-an-alert-flaps). |
| **Notifications turned off**, **Alert rule paused**, **Alert rule removed**, **Alert no longer active**, **No alert for its state** | The card closed without the commitment recovering, which may still fail. A model's **Notifications** were switched off, or Grafana paused or deleted the alert rule, or Grafana no longer has the alert and sent no resolve. |
| **Alert back** | The alert came back on a card closed for one of those reasons, with the state it's in and the reason. It's the same incident. |
| **Test card expired** | A test card nobody resolved closed after 24 hours. |

A small image of the tree sits under the rows that have one. Select it to see it full size.

## What to know

- AzX Health Models writes an event when it happens. An alert from before the events were recorded has none: the box
  says "Events are recorded from" and the time. An alert nobody was notified of (no team receives it, notifications off,
  filtered, held or muted) still has its Fired row, without an image, and its Recovered row.
- Events are kept for **Timeline kept** on the **Configuration** page's **Database** tab, 400 days by default (and
  never less than **Records kept**). The images go with them, once no event and no open card shows them.
- The numbers are kept as long as the events: an incident's number is forgotten with its timeline, and is never given
  to another incident.
- Everyone who can open the alert's drawer can read its timeline. Only Editors and Admins see the error text of a failed
  delivery, as on **Diagnostics**.
- An alert whose card closed for one of those reasons shows the status **Paused** (a paused rule) or **Closed** in the
  drawer and the lists, not **Firing**.
- A card's **Timeline** button opens the timeline of the incident that card belongs to, also after a newer incident of
  the same alert has started.
- An alert that Azure raises again with another severity (Degraded, then Unhealthy) is one timeline: it's the
  incident of one card. A resolve that comes while the entity still fails in the model is held for up to five minutes:
  the alert that follows (Degraded resolved, Unhealthy raised a minute later) is a state change, not a recovery and a
  new card. When none follows, the card closes after the five minutes.
