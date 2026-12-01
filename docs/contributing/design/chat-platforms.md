# Chat platforms

Design for posting the alert cards to more than Teams (Slack first). How the cards work today is in
[alerting.md](alerting.md) and, for users, [Notifications](../../notifications/how-it-works.md); the next step is Slack.

## What's built

- **The notifier** (`pkg/engine/notify/notify.go`, `pkg/engine/notify/watch.go`, `pkg/engine/notify/records`) has no Teams logic. It:
  - groups the alerts into one card per commitment;
  - renders the graph images;
  - keeps the open cards and the mutes (one per notification group, so per commitment in every channel);
  - runs the watcher and the thread lines, and holds back new cards and thread lines while a commitment is muted.
- **The channel interface** (`pkg/engine/notify/card/channel.go`): `channel` posts a card; `updater` also updates it in place and replies in
  its thread, and reports a card that's gone (`errCardGone`). The notifier hands over a `notice` (the alerts,
  images and the commitment's mute) and thread lines (`threadLine`, `phaseLine`); the channel renders it (Teams:
  `cardState.mute` becomes the "Muted until …" line and the Mute / Unmute button).
- **Channels by kind:** the notifier holds its channels by kind (`notifier.channels`; the one kind today is
  `teams`) and hands each card to every one (`send`).
- **References say their channel** (`messageRef`: `kind` plus the channel's own `ref`, which only that channel
  reads). The store keys cards by kind and group (`records.CardKeyOf`), and updates, replies and the watcher go to the
  card's kind.
- **A post's link** (`Ref.Link`): the channel's `Post` returns the address of the message it posted, an opaque URL, and
  `""` when it can't tell (a Workflow link, email). The notifier puts it on the `posted`
  event (`detail.link`) without reading it, and keeps it out of the card's record, whose reference rides in the Resolve tokens; the alert timeline's Posted row links it (https only, new tab). To build
  one a channel may need where the target sits, so the notice carries `Notice.Space` (Teams: the Microsoft 365 group
  of the channel's team, from the team's saved `teamsTeam`: `Team.Spaces` by kind, valid for the team's own target only, so
  not for a model subscription's channel; also for a Following copy). Teams builds the deep link to
  a channel message from the activity the bot gets back (`teams/messagelink.go`); Slack returns
  `chat.getPermalink`'s URL the same way.
- **Targets per team and kind** (`notify.Team.Targets`, built from the team's settings in `pkg/platform/operations` (`team.go`)):
  the team's channel is its `teams` target, its Workflow link `workflow`, its contact point `enriched`. A destination is
  a channel kind the notifier has with a non-empty target; a model subscription's channel replaces the `teams` one.
- **Teams** (`pkg/engine/channels/teams/teams.go`): the bot (`teamsBotChannel`, an `updater`, over `pkg/engine/channels/teams/teamsbot.go`) and the Workflow link
  (`teamsWorkflow`, post only), both rendering with `pkg/engine/notify/card` (`card`, `threadMessage`).
- **Email** (`pkg/engine/channels/email`, kind `email`; user page [Email](../../notifications/email.md)) is an `updater` over the app's own
  SMTP settings: jsonData `smtpHost`, `smtpPort`, `smtpFrom`, `smtpFromName`, `smtpUser`, `smtpTls` and the secret
  `smtpPassword`, provisioned from `GRAFANA_SMTP_*` (locally Mailpit), checked on the Configuration page (connect,
  STARTTLS, sign in; PLAIN sign-in needs TLS, which `net/smtp` enforces for a remote host). A team's addresses
  (`teams.<id>.email`) are its `email` target, the addresses comma separated, so routing, Following copies, Mute, maintenance
  and Notifications apply as for any chat.
  - **A card is a thread.** The first notice is a new message with a Message-ID that is stable per card
    (`card.EmailThreadID`: the team's group and when the incident started). The card's reference keeps the Message-ID,
    the subject and the team, never an address: the Resolve token carries the reference and shows in URLs and logs. A
    reply (`In-Reply-To`, `References`, `Re: <subject>`) goes to the team's addresses as they are when it is sent
    (`Channel.Addresses`), so a removed address leaves the thread.
  - **`Update` sends nothing.** It keeps the notice for 30 seconds (at most 16, one per thread) for the `Reply` the
    notifier sends right after, on a state change; the watcher's reply for a dependency change has no notice. A reply
    uses a notice once, and a notice no reply followed expires, so it can't give its image to a later reply.
  - **The image is attached from memory** (`card.GraphImage.PNG`, never stored) as `cid:`, with no storage account and
    no expiry. A team with an email address makes the app draw without a storage account (`attachesImages`). A
    image reused from storage isn't attached again.
  - **A team can link the image instead** (`operations.Team.EmailImages` `linked`, only with the images storage; the
    save is refused without it): the body's `<img>` is the card's signed link (light, else dark), nothing is attached,
    and a notice without a link (the upload failed) attaches the PNG as above. The channel reads the setting per team
    (`Channel.LinkedImages`), a Following copy by the team it was made for, and sets `card.Notice.LinkedImages`.
  - **The Resolve link is in the first message:** the token needs the card's reference, which email knows before it posts
    (`card.Notice.SignResolve`); the chats get theirs in the update after the post. It expires after 30 days and email
    doesn't renew it, because the renewal redraws the card and email can't.
  - **The content** is `card.EmailMessage` and `card.EmailReply`, from `cardState` with the text as typed
    (`cardState.raw`: no Markdown escapes). The HTML has a light version inline and a dark one in a media query, with the
    `[data-ogsc]` and `[data-ogsb]` selectors for Outlook.com and the new Outlook; no text has a background of its own,
    so classic Outlook's inversion stays readable. Long headers are folded (the To addresses, the encoded subject).
  - **A failing email is heard:** its delivery result is the team's `email` delivery, and `notify/unreached.go` raises
    the team's alert through its contact point when it keeps failing, as for the chats.
  - **The test email** is `POST teams/{id}/test?kind=email`.
- **Slack** (`pkg/engine/channels/slack`, kind `slack`; user page [Slack cards](../../notifications/slack.md), setup kit
  `slack-app/`) is an `updater`, a `mentioner` and a `checker` over a Slack app's bot token (the secret `slackBotToken`,
  provisioned from `GRAFANA_SLACK_BOT_TOKEN`; the app has no inbound calls). A team's `slack` setting (a channel ID, a pasted link
  is reduced to it) is its `slack` target, independent of its Teams and email targets: a team posts to any of them, each with
  its own delivery result.
  - **The card** is `card.SlackMessageOf` (Block Kit from `cardState`: header, meta line, cause, Model line, image, link
    buttons) and the thread line `card.SlackThread`; `Post` is `chat.postMessage` (its `chat.getPermalink` is `Ref.Link`),
    `Update` `chat.update`, `Reply` `chat.postMessage` with `thread_ts`. The reference is the channel and the message's `ts`.
  - **Images:** Embedded (the `slackImages` setting) uploads the PNG with the files upload v2 calls and shows it as a
    `slack_file` block, once per image (the channel remembers the hash); Linked shows the storage link as `image_url`.
  - **Mentions** are `<!subteam^ID>` of a Slack user group. A mention has a `chat` (absent: Teams, `slack`); the notifier
    reads a channel kind's own mentions (`mentionsOf(team, kind)`), so a team with both channels has two lists.
  - **Failures** are explained in words with the next step (`card.Failure`, `explain.go`): the app not in the channel, no such
    channel, a refused token, a missing scope. A 429 waits `Retry-After` and sends again.
  - **A post that timed out** after Slack accepted it can produce a second card, as with Teams: the notifier didn't get the
    reference, so the retry posts again.
  - **A refused image** (invalid_blocks or a file error with a `slack_file` block) is posted again without the image block and
    with "Graph not shown"; the image never blocks the card. A replaced file is deleted (`files.delete`) when no message
    shows it (the channel's memory, not stored).
  - **Rate limits:** a 429 is retried once when `Retry-After` is 5 s or less, else the call fails at once and the notifier's
    retry takes it from there, so a throttled channel can't hold up other teams' cards.
  - **The fake** is `slackfake` (served by fakechat under `/slack/`, records at `/_fake/slack/messages`), on whenever the fake
    Teams channel is.

## The design

**A channel** is the Teams bot, the Teams Workflow link, Slack, and so on. It does:

| Action                                        | Teams bot             | Teams Workflow link | Slack                               |
| --------------------------------------------- | --------------------- | ------------------- | ----------------------------------- |
| Post a message to a target, get its reference | Bot Connector         | the Workflow link   | `chat.postMessage`                  |
| Update it (optional)                          | Bot Connector update  | —                   | `chat.update`                       |
| Reply in its thread (optional)                | reply to the activity | —                   | `chat.postMessage` with `thread_ts` |

Without update, the resolve posts a new message. Without reply, the thread lines go into the card's next update, or
nowhere when the channel can only post.

**Renderers:** one per message format, from the same content (`cardState` and the thread lines):

- Adaptive Card 1.5 for Teams;
- Block Kit for Slack.

Each keeps its own limits: 28 KB through Teams' Workflow link and ~100 KB through the bot; Slack allows 50 blocks
and 3,000 characters per text block. Each also has its own time format (Teams' `{{DATE()}}`, Slack's
`<!date^…>`).

**Targets per group and kind:** a group says where its cards go for each channel kind:

```json
{
  "key": "app-a",
  "team": "<team uid>",
  "channels": { "teams": "19:…@thread.tacv2", "slack": "C0123…" }
}
```

- **Kinds at once:** a group can use several kinds; the card goes to each. One kind failing fails the notification, so Grafana
  resends it to every kind: harmless where the channel updates its card, a duplicate where it can only post (then
  answer success when one kind got it, and log the rest).
- **No target:** a kind the group has no target for uses that channel's default target.
- **Today's setting:** the single `channel` reads as the Teams entry.

**Message references say their channel,** stored as kind plus reference. Updates, thread replies and the watcher go
back to the same channel. A card posted to two channels has two references.

**Settings and secrets:**

- what the Configuration page shows: which channels are on, and their default targets;
- credentials (Slack's bot token, the Teams bot's secret) in the app's encrypted settings (`secureJsonData`) or the
  ini file, never in `jsonData`.

**Buttons** stay link buttons (`Action.OpenUrl`, Slack link buttons). Mute links to the app's Mute page with the
card's key, the same for every channel. Interactive buttons, such as Acknowledge in
the chat itself, need each chat to call back into Grafana with the request signed, so they're a separate step for
each channel.

## What stays with Grafana

PagerDuty, on-call, webhooks and other channels that only notify go through Grafana's own contact points. We
build a channel where updating the card in place and the thread add something: chats, and email, which threads a card
and carries its image.

**Enriched alerts back to Grafana.** So that those contact points get what the card has, the open cards go back to
Grafana as alerts of their own:

- **Not by posting.** Grafana's built-in Alertmanager takes no alerts posted to it: `POST
/api/alertmanager/grafana/api/v2/alerts` is the route of a datasource-backed Alertmanager (it needs
  `alert.instances.external:write` and answers "data source not found" for `grafana`), and the built-in one has no route
  that takes external alerts. So the content goes through an alert rule.
- **The channel** (`pkg/engine/notify/enriched.go`, kind `enriched`) is a `card.Updater` that sends nothing. A team's
  contact point is its target in this channel, beside its Teams channel or Workflow link (`teams.<id>.contactPoint`),
  so the routing and the Following copies name it like any chat, and the card is kept under the team's group (`team:<id>|`
  or `team:follow:<id>|` for a copy). The notifier keeps a card for it in the store like for every chat, so Mute, the
  Notifications switch, the render wait (the card exists once its images are ready) and the resolves apply without
  special cases. Its thread replies are dropped: the thread is not in the alert.
- **The resource** `GET /open-cards?team=<ID>` returns the firing cards of that channel under the team: its routed cards
  and its Following copies, not muted, not the read error, and only while Notifications are on. Each is
  `card.EnrichedAlert(Notice)`: labels `team_id` (the Grafana team's ID: the name would change the alert's identity on a rename or a failed read, so it is the rule's annotation `team` and title instead), `copy` (a copy only: `true`), `model`, `commitment`, `owner` (the model's owner team's name), `state`, `severity`, `source` (`azure` if the alert has Azure links, else `custom`), no model ID; the
  annotations are the card's summary, description, state, since, the graph image (`image_url`, the stable copy of the rendered one: the light one with Image theme `both`),
  `model_url`, `entity_url` and Azure's links.
- **The query** `openCards` with the field `team` (datasource, `pkg/datasource/alerts/opencards.go`; without a team it
  answers nothing) reads the resource as the datasource's service
  account (`plugins.app:access`, like the custom models' states) and returns one numeric-multi frame per card, value 1.
  The resource allows Editors, Admins and that account (`sa-<org>-extsvc-azxmod-healthmodels-datasource`).
- **Identity:** a changed label value is a new alert, so the frame holds only labels that are fixed while the card's
  state is: `alertname`, `azxmod_enriched`, `team_id`, `copy`, `model`, `commitment`, `owner`, `state`, `severity`, `source` (a label of the
  `firedAlerts` frames, from the source: `azure` or `custom`), `summary` (commitment and state), `model_url`,
  `entity_url` and `image_url`. Nothing that changes while the card is open: no description, no start time. A new state
  is a new alert, the old one resolves.
- **The image:** the card's images get a new link on every draw (a name with the time, a SAS expiry from now), and
  Teams caches by link, so the cards keep those. For the enriched alert the rendered image (the light one with `both`) is uploaded a second time
  under `enriched/<group key hash>-<state>-<start>.png` with a SAS expiry of the start plus `imageLinkDays`
  (`card.StableImageName`): overwritten on every redraw, the same link each time. Only while a team has a contact point.
- **The rules** "AzX Health Models enriched: <team>" (`pkg/features/install`, same folder and interval as the other rules,
  uid `azxmod-healthmodels-enriched-<team ID>`, one per team with a contact point; a team ID that would make the uid
  longer than Grafana's 40 characters has none; a team that loses its contact point or is deleted loses its rule; synced when a team's settings
  change and with the other rules): label `azxmod_enriched="true"`, annotations templated from the
  series' labels, pending period 0, errors keep the last state (`execErrState: KeepLast`, like the main rule: a failed
  read resolves nothing), no data means no open cards (`noDataState: Ok`). The alert follows the card with the delay
  of one rule interval. Its labels are at most 500 characters each (Grafana's state history stores them as
  annotation tags and skips longer values): `model`, `commitment` and `summary` are cut. A link that is longer is
  written with the model ID's slashes unescaped, the entity's then gives way to the model's `model_url`, and a link
  that still doesn't fit (`model_url`, `image_url`) is left out.
- **A contact point that is gone:** a team whose contact point Grafana no longer has (deleted, or dropped from
  provisioning) gets no rule (`enrichedTeams`: a rule to a missing receiver can't be written), keeps the setting, and
  its settings say "the contact point is gone" (`contactPointMissing`, read from Grafana's list when the team is read).
  A list that can't be read changes nothing.
- **Routing:** each rule has `notification_settings` (simplified routing) to its team's contact point, grouped by `alertname`, `model` and `commitment`, so the notification
  policy graph doesn't apply to it. A rule with its own contact point can't also be routed by a policy, which is why
  there is no policy route; silences still match. The other rules route straight to the app's contact point; a team
  can't pick that one (the save is refused), and `/notify` drops alerts that carry the label all the same.
- **The contact points** come from `GET /api/v1/provisioning/contact-points`, read with the app's service account
  (`alert.notifications.receivers:read`, already in `plugin.json`) and served to the team settings as `GET contact-points`,
  because a team admin can't list them in Grafana.
- **Source-neutral:** the content comes from `cardState`, so custom models' alerts are enriched the same way.

## Building today's features so this stays easy

- New card content goes into `cardState` (or the thread lines), not only into the Adaptive Card JSON.
- The notifier calls post, update and reply through `channel` and `updater`, without knowing the channel.
- Group targets and stored references carry the channel kind; nothing outside a channel reads its reference.
