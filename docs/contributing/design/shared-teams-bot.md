# The Teams bot: who owns it, who may post, and when a card doesn't arrive

Decided and built: the team hears it (`notify/unreached.go`), the test card (`notify/testcard.go`) and the quiet
check (`notify/channelcheck.go`). Left: the two live tries at the end of the [build plan](#build-plan). Today's bot is in
[teams-card.md](teams-card.md#senders); the setup steps are in [teams-app/README.md](../../../teams-app/README.md).

## The decision

- **No Azure Bot.** The bot is registered once in the Teams Developer Portal (**Tools** > **Bot management**), in the
  Teams tenant. No Azure subscription, no managed identity.
- **Grafana holds the bot's ID, tenant and secret** (`teamsBotAppId`, `teamsBotTenantId`, `teamsBotAppSecret`) and
  signs in as the bot. It works from anywhere, so Grafana in another tenant than Teams needs
  nothing more: `teamsBotTenantId` is the Teams tenant and `teamsTenantId` stays empty.
- **The Teams app package is built once per bot**, not per Grafana: `teams-app/build.sh <bot app ID>`. Teams ties an app
  to a bot ID (`bots[0].botId`), so that much can't be avoided. Grafana doesn't build or offer the package: the
  people who upload it to Teams aren't Grafana's admins.
- **One bot per trust boundary**: usually one per Grafana, or one for production and one for the rest.
- **A team picks its Grafana in Grafana**: it adds the app in Teams and pastes the channel's link in its team settings.
- **Who owns the bot is the Teams side's business.** The setup doesn't ask for owners or contacts.

All of that worked before. What's added is [the alert when a card doesn't arrive](#when-a-card-doesnt-arrive).

## Who may post where

The Bot Connector takes a token for the bot's app ID and nothing else. There is no credential per team or per
installation: a Grafana that holds a bot's secret can post to every team that added that bot's app. So the lock is two
things together: which app a team added, and which Grafanas hold that bot's secret.

| Setup | How | Effect |
| --- | --- | --- |
| Several Grafanas, one bot | The same ID and secret in each | One Teams app. Each Grafana can reach every team that has it. The secret is renewed in each. |
| One bot per Grafana | A second bot, its app built with `build.sh -id <GUID> -name-suffix "(Test)" <bot app ID>` | Two apps in the Teams tenant. A team that added only one can be reached only by that bot's Grafana. |

Inside one Grafana the route is a setting, not a lock: model → its owner (a Grafana team) → that team's channel. A model
subscription can name another channel; a following team gets copies in its own.

## When a card doesn't arrive

A post to Teams can fail: the app was removed from the team, the channel is gone, the app is blocked, Teams doesn't
answer, the bot can't sign in. Teams can't carry that news, so it goes out through Grafana.

**One problem, to the team.** Every cause is the same problem for the team: _your cards don't reach Teams_. It goes to
the team, through the contact point the team already sets in its team settings, and the email says who to contact. A team
without a contact point gets nothing sent; it sees the problem in its team settings. That's its choice.

| Why the post failed | Teams' answer | The email says |
| --- | --- | --- |
| The app was removed from the team | 403 `BotNotInConversationRoster` | Add the AzX Health Models app to the team again, then send a test card. |
| The channel is gone | 404, or 400 naming the conversation | Paste the new channel's link in your team settings. |
| The bot can't sign in | Entra refuses the token | Contact your Grafana admin. |
| The app is blocked in the organization | 403 `BotDisabledByAdmin` | Contact your Microsoft Teams admin. |
| Anything else | | Contact your Grafana admin; the team's settings show the error. |

The bot is shared, so when it can't sign in every team with a contact point gets the email at once, and the Grafana
admin hears it from several teams. That's accepted: better than from none.

**How it gets there.** Grafana's built-in Alertmanager takes no posted alerts
([chat-platforms.md](chat-platforms.md#what-stays-with-grafana)), so a plugin raises an alert only through a rule
that queries it. The team's rule already exists: one per team with a contact point (`install.EnrichedTeam`,
`ids.EnrichedRuleUIDOf`), reading `GET /open-cards?team=`. That rule also carries this problem as one more series.
No new rule, no new setting.

**When.**
- The team's status per destination is `records.Delivery`: the last result, and since when. It's set by real cards, by
  the test card, and by the quiet check.
- The problem is reported once a destination has been failing for `max(2 × check interval, 1 min)`, so one failed try
  stays quiet. The wait is in the plugin, not the rule: the team's rule sends its enriched alerts at once (`for: 0s`).
- Grafana sends the first email after the group wait, a reminder once a day (`repeatInterval: 24h`, as the rule has
  today), and one when it's fixed.
- Plugin errors don't reach the team: the team's rule has `execErrState: KeepLast`.

**Nothing is lost.** A failed post answers Grafana 502 and Grafana sends the notification again on each flush, so the
cards appear once the cause is fixed.

### The secret's end

- **No date is entered, and none is read.** Entering the secret's end date in Grafana was decided against, and nothing
  warns before it. Reading it from Entra would need a Microsoft Graph permission (`Application.Read.All`, with admin
  consent), and the bot asks for none.
- **After it ends**, Entra refuses the sign-in (`AADSTS7000222`), the posts fail, and the teams get "contact your
  Grafana admin" like for any sign-in failure. `azidentity` keeps a token until near its end, so the posts fail from when
  that token runs out; a restarted plugin fails at once.
- Renewing: a bot can have two secrets at once. Add the new one, enter it in every Grafana that uses the bot, check
  "Signed in", then delete the old one.

## Build plan

The order is 1 → 2 → 3: phase 1 is useful alone, phase 2 tests it manually, and phase 3 waits for a live try.

1. **The team hears it.**
   - `notify/enriched.go`: `HandleOpenCards` also returns a series "Your cards don't reach Teams" while the team's bot
     channel or Workflow link has been failing longer than the wait. Labels: `problem`, `summary`, `reason`,
     `next_step`, `through`, all stable while the problem lasts (a changed label is another alert). Not while
     Notifications are off. It ends with the next post or check that works.
   - `install/rules.go`: the team's rule gets a `description` annotation from `next_step`. Its grouping
     (`alertname`, `model`, `commitment`) already keeps the series apart from the health alerts.
   - `teams/explain.go`: add `BotDisabledByAdmin`. Each reason gets its next step from the table above.
   - Tests: reported only after the wait, gone when fixed; nothing with Notifications off; each reason's next step.
2. **Send test card.** `POST /teams/{id}/test` (Editors, Admins) posts a short test card through the team's bot channel
   and Workflow link and records the result like any card. A **Send test card** button in the team settings
   (`src/pages/Teams/Team.tsx`) shows it. Tests with `teams/teamsfake` and Jest.
3. **The quiet check.**
   - Tried live with the bot's token:

     | Call | Standard channel, app in the team | Shared channel, app added | A channel ID that doesn't exist |
     | --- | --- | --- | --- |
     | `GET /v3/conversations/{channel}/pagedmembers?pageSize=50` | 200 | 502 `ServiceError` | 404 `ConversationNotFound` |
     | `GET /v3/conversations/{channel}/members` | 200 | 200 | |

     Not tried: the answer after the app is removed from the team. Built on the documented 403
     `BotNotInConversationRoster`, as for a post; if the members call answers otherwise, the check changes nothing
     and the next real card reports it.
   - `BotChannel.Check` (`card.Checker`): `pagedmembers?pageSize=50`, and `members` when that answers 5xx (a shared
     channel), posting nothing. The watcher asks each team's bot channel every five minutes
     (`notify.checkChannels`).
   - A check sets or clears only the failures it can see (`card.Failure.Checkable`: sign-in, not in the team,
     blocked, channel gone): a passing check doesn't clear a real post that failed for another reason, and a check
     that failed itself (Teams didn't answer) changes nothing.
   - `teamsfake` gets a members endpoint. Workflow links can't be checked without posting; they rely on real cards and
     the test card.
4. **Docs.**
   - `docs/notifications/ms-teams.md`: set a contact point in your team settings, and what you get, with the reasons table.
   - The team settings docs, CHANGELOG, `CLAUDE.md`, and this page's status.
5. **Live.** Tried in local compose with the trial bot and Mailpit as a team's contact point: a
   test card reaches the channel; a channel ID that doesn't exist fails the post with 404 `ConversationNotFound`; the
   email arrives after about a minute with the reason and the next step, and the resolved one after the next test
   card. Two things it found: Teams refuses an `ActionSet` without actions (a card without links), and a 400's
   reason must be read from Teams' answer, not from the request's path, which says "conversations" on every call.
   Still to do: remove the app from a trial team and check what the members call answers.

## Decided against

- **Entering the secret's end date**, or any warning before it ends.
- **An operators' setting or a central rule.** The team gets it, and it knows whom to contact.
- **A fallback route** through the Workflow link: if Teams fails, it fails again.
- **A heartbeat tied to the plugin.** Whether Grafana is up is the admin's own monitoring.
- **Logs or metrics shipped by the plugin.** It logs "Posting the alert card failed", with the team and the error, and
  Grafana counts failed webhook notifications; collecting them in Log Analytics or Prometheus is the admin's choice.
- **Setup steps about who owns the bot.**

## Options, not built

- **A bot per Grafana team.** The bot is one Grafana-wide setting today. Per team it would be an ID and a secret on the
  team's document, sealed like the Workflow links (`pkg/platform/seal`); "the bot can't sign in" would then reach only that
  team. Little gain: inside one Grafana an admin routes any model to any channel anyway.
- **Several Teams tenants from one Grafana.** Unlikely to be needed. The channel link carries its tenant
  (`…&tenantId=…`), which `teamsChannelID` drops; it would be kept next to `channel` and sent with each post. Channels
  stored without one keep using `teamsTenantId`, else the bot's tenant, so nothing stored changes. To check first:
  whether a shared channel's link carries the tenant the Bot Connector expects.
- **SMTP variables in the Azure examples**, for teams whose contact point is email there.

## Ruled out

- **Choosing the Grafana from inside Teams.** A notification-only bot receives nothing. Receiving needs a public
  messaging endpoint, and a bot has one, so several Grafanas would need a relay in front of them.
- **One app published for every organization.** The bot's secret would be the publisher's, so every card would go
  through a service the publisher runs.
- **Posting the alert into Grafana's Alertmanager.** Its built-in Alertmanager has no route for posted alerts.
