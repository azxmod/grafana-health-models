# Troubleshoot notifications

Find out why a card didn't arrive, why one stays open, or why Grafana can't read the models. This page is for team
admins and Grafana Admins.

## Find out why no card was posted

Start with the model's **Settings** tab: is **Post alert cards** off? The **Diagnostics** page names an alerting entity that no team receives, and lists the models without an owner and the
teams without a channel. A commitment you muted with **Mute** isn't shown there, because a mute applies to one
commitment, not to the model. The images are on the Diagnostics page's Rendering tab.

## Check whether a channel accepts the cards

The team's settings show the last result of each destination next to it: "Working since 10:42", or "Failing since 10:42"
and the problem in plain words. The time is when the result last changed.

To try a destination, select **Send test card** in the team's settings. It posts a card titled "TEST · Test card" through
the saved channel and Workflow link, and shows the result. Team admins and Grafana Admins can send it.

The plugin also checks each team's bot channel every five minutes. The check posts nothing: it asks Teams whether
the app is still in the channel. So a removed app or a deleted channel shows before an alert is due. A Workflow link
has no such check: its result comes from its cards and test cards.

| Problem shown                                                                                   | Do this                                    |
| ----------------------------------------------------------------------------------------------- | ------------------------------------------ |
| The AzX Health Models app isn't in this team or channel: add it in Teams, then post a test card | Add the app to the team in Teams           |
| The channel wasn't found: check the channel ID                                                  | Paste the channel's link again             |
| The bot can't sign in (see Configuration > Teams)                                         | Check the bot's secret                     |
| The Workflow link didn't accept the card                                                        | Make a new Workflow in the channel         |
| Your organization blocked the AzX Health Models app in Teams                                    | Ask your Microsoft Teams admin             |

The **Teams** list marks a team only when its last card failed. Teams that use a Workflow link or a contact point aren't counted there, and a contact point has no
result: Grafana sends those.

## Get an alert when your cards don't arrive

Teams can't tell you that your cards don't arrive. To hear about it another way, give your team a contact point,
such as the team's email. See [Give your team a contact point](contact-points.md#give-your-team-a-contact-point).

When your team's bot channel or Workflow link keeps failing, that contact point gets the alert **Your health model
alerts don't reach Teams**. When your team's [emails](email.md) keep failing, it gets **Your health model alerts don't
reach you by email**. It says why, and what to do next:

| Why                                        | The alert says                                                |
| ------------------------------------------ | ------------------------------------------------------------- |
| The app isn't in the team or channel       | Add the app to the team in Teams again, then send a test card |
| The channel wasn't found                   | Paste the channel's link in your team settings again              |
| The bot can't sign in                      | Contact your Grafana admin                                    |
| Your organization blocked the app in Teams | Contact your Microsoft Teams admin                            |
| The Workflow link didn't accept the card   | Make a new Workflow in the channel and paste its link         |
| Teams refused the cards for another reason | Contact your Grafana admin; your team's settings show the error    |
| The mail server refused the email          | Check the addresses and the SMTP settings                     |

The alert starts after the destination has failed for at least a minute, and for two of the plugin's checks of the
health models. You get a reminder once a
day, and a message when the cards arrive again. Grafana sends each card again until Teams takes it, so the cards
appear once the cause is fixed.

The bot posts through the Bot Connector REST API. Microsoft Graph can't do this: with application permissions it only
posts channel messages for migrations.

## When Grafana can't read the models

The second rule, **Health models unreadable**, alerts when the datasource can't read the models. It posts a
card that says "Grafana can't read Azure". A short error doesn't alert, only one that lasts.

With several AzX Health Models datasources, each has its own rule and its own card. The card names the datasource
("Grafana can't read Azure (Tenant B)"), so one datasource that can't sign in doesn't hide another. When you remove a
datasource, its card closes as "Alert rule removed".

While the card is open, **Alerts** > **Open cards** lists it, one row per team and channel, and a select opens its
drawer: the cause and the [timeline](../alerts/alert-timeline.md) (the post to each team, and "Reads again after 12 min" when it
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
new cause when it's not. The reopened card mentions no one again, because it's one incident. A mute on the card
still applies: the card is updated, but its thread stays quiet.

After 30 minutes, or after someone closed the card with Resolve, the next error is a new card. The email has the
same cause and error.

Alerts that still fire after an outage are posted late, not lost. The rule reads what's firing now.

## Close a card left open

A card closes when Grafana sends the resolve.

When Grafana pauses or removes the alert rule, it resolves the alert and says why. The card then closes as "Alert rule
paused" or "Alert rule removed", not as "recovered": the heading says it and the thread has one line, because the
commitment may still fail. A model whose **Post alert cards** are switched off closes its cards as "Notifications turned
off". An entity that still fails after its alert was removed, or that moved to a state it has no alert for, closes its card as "No alert for its state" after five minutes. When the rule comes back and nothing recovered in between, the same card and incident go on.

Sometimes no resolve comes at all: a rule removed while it fired, or a notification that never arrived. The plugin
checks every card each round. Once Grafana has had no such alert for five minutes, over two checks, it closes the
card. A silenced alert is still there, so its card stays. If the entity is Healthy in the model, the card closes as
the recovery it was. If it still fails, the card closes as "Alert no longer active".

Sometimes a card stays open anyway: the plugin lost its state and no longer knows the message.

A firing bot card has **Resolve** in the menu of its last button. It opens the Resolve page. The page asks the
datasource what the model has fired now, the way the alert rule does, and offers what fits:

| What the page finds                                     | What it offers                                            |
| ------------------------------------------------------- | --------------------------------------------------------- |
| The alert has stopped, or no longer exists              | **Resolve**: the card closes                              |
| The alert still fires, and the plugin knows the card    | **Acknowledge** and **Mute**. A firing card isn't closed. |
| The alert still fires, and the plugin lost the card     | **Reconnect**: the plugin takes the card back             |
| The card is closed already, or a newer card replaced it | Nothing. The page says so.                                |

If the page can't tell whether the alert fires, it offers nothing. That happens when Azure can't be read.

- **Resolve** redraws the card as closed. It reads "Checkout closed by <login>" with the time. The thread says "Closed
  by <login>; the alert had stopped".
- If the plugin has no record of the card, the message becomes one short line. It reads "Closed by <login>. Grafana had
  no record of this card." It has no buttons.
- **Reconnect** rebuilds the card from what fires now. From then on it updates and closes like any other card. The old
  images aren't restored. A mute that only the lost records held isn't either.

The alert's drawer on the **Alerts** page also has **Resolve**, for a team admin of a team that got the card and for Grafana
Admins. It closes the card for every team, whether or not the alert still fires, with an optional reason that the thread
shows: "Resolved by <login>: <reason>". See [the alert drawer](../alerts/mute-acknowledge-resolve.md#resolve-an-alert).

### Rules of the Resolve page

- The team's members and org Admins can use the page.
- A Resolve link that the plugin didn't sign is refused. The link was altered, or the state encryption key changed after
  the card was posted.
- A Resolve link works for 30 days after the card's last notification. While a card is open, the plugin gives it a new
  link three days before the old one ends. A link on a card that was closed or replaced can expire. The page then says
  so, and the newest card has a working link.
- If the page can't redraw the card at once, it says so. The card is closed, and the message follows within one check
  interval.

### Close a card by its Teams link

When a card's **Resolve** button is out of reach, use the
Resolve page without a link. It's also linked from the owner's page.

The card must be in a channel an owner has set up.

1. In Teams, open the card's menu and choose **Copy link**.
2. Open **Resolve** (**AzX Health Models** > an owner > **Close it by its Teams link**) and paste the link.

If the plugin knows the card, the page works as described in [Close a card left open](#close-a-card-left-open). If not, it can't know the alert. It warns that a new card
comes with the next notification when the alert still fires. **Close** then replaces the message with the short
closed card. Org Admins and the admins of the team whose channel it's can do this. Members can't.
