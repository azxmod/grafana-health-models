# Teams cards: reference

Fields, problems and limits of the cards in Microsoft Teams. How a card looks and what its buttons do:
[Microsoft Teams cards](ms-teams.md). Setting the bot, the app and the channels up:
[the Teams app runbook](../../teams-app/README.md).

## Find a channel's ID

1. In Teams, point at the channel's name and select **More options** (…).
2. Select **Copy link**.
3. Take the part of the link between `/channel/` and the next `/`.
4. Replace `%3A` with `:` and `%40` with `@`.

For example, the link `https://teams.microsoft.com/l/channel/19%3Aabc123%40thread.tacv2/Alerts?groupId=…` has the ID
`19:abc123@thread.tacv2`.

On the owner page you can paste the whole link. The plugin keeps the ID.

## See whether a channel accepts the cards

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

The **Teams** list marks a team only when its last card failed. Teams that use a Workflow link or a contact point are not counted there, and a contact point has no
result: Grafana sends those.

## Get an email when your cards don't reach Teams

Teams can't tell you that your cards don't arrive. To hear about it another way, give your team a contact point,
such as the team's email. See [Give your team a contact point](other-channels.md#give-your-team-a-contact-point).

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

## Close a card left open: the rules

- The team's members and org Admins can use the page.
- A Resolve link that the plugin didn't sign is refused. The link was altered, or the state encryption key changed after
  the card was posted.
- A Resolve link works for 30 days after the card's last notification. While a card is open, the plugin gives it a new
  link three days before the old one ends. A link on a card that was closed or replaced can expire. The page then says
  so, and the newest card has a working link.
- If the page can't redraw the card at once, it says so. The card is closed, and the message follows within one check
  interval.

## Close a card by its Teams link

When a card's **Resolve** button is out of reach, use the
Resolve page without a link. It is also linked from the owner's page.

The card must be in a channel an owner has set up.

1. In Teams, open the card's menu and choose **Copy link**.
2. Open **Resolve** (**AzX Health Models** > an owner > **Close it by its Teams link**) and paste the link.

If the plugin knows the card, the page works as above. If not, it can't know the alert. It warns that a new card
comes with the next notification when the alert still fires. **Close** then replaces the message with the short
closed card. Org Admins and the admins of the team whose channel it is can do this. Members can't.

## Following copies: the commitments filter

**Commitments only** looks the entity up in the model's graph, remembered for 15 seconds. The plugin waits at most 3
seconds for the graph, so a slow graph never holds up other teams' cards. If the entity can't be looked up in time and was
never looked up before, no copy starts for that notification; the next one tries again.

## Limits

| What | Limit |
| ---- | ----- |
| A Workflow link's message | 28 KB. |
| Teams answers 429 or 503 | The plugin sends again after `Retry-After`, 3 attempts; Grafana sends the notification again at its next flush. |
| The graph image | Drawn by the plugin; the images storage holds the linked image: [Graph images](../hosting/rendering.md). |
