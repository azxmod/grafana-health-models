# Microsoft Teams: the card, the bot, threads

Notes for maintainers on how the alert cards look and reach Teams. For users: [Microsoft Teams cards](../../notifications/ms-teams.md). The rules, delivery, Mute and groups are in [alerting.md](alerting.md); the
channel-neutral design in [chat-platforms.md](chat-platforms.md).

## The card (`pkg/engine/notify/card`, `pkg/engine/notify/notify.go`, `pkg/engine/notify/images`)

Rules for changing it are in the `adaptive-cards` skill. Adaptive Cards 1.5:

- **Header**: the state's catalog icon (ErrorCircle, Warning, CheckmarkCircle) and the heading,
  both colored by state (Attention, Warning, Good). The heading is a sentence led by the commitment ("Checkout is
  unhealthy", "Checkout recovered", "Grafana can't read Azure"). No colored band: Teams pads a styled container by
  ~60 px.
- **Badges** at the top right (`Badge`, `shape: Rounded`): Azure's state while firing ("New" Default Filled,
  "Acknowledged" with a checkmark Default Tint) and the severity (Sev0/1 Attention, Sev2 Warning, others
  Informative, Subtle once resolved). `Tint` on a colored style adds a colored outline; `Subtle` Filled is
  near-black.
- **Description**: Azure's, firing only, 3 lines; from 160 characters a "More ⌄" / "Less ⌃" toggle swaps in the
  full text (Teams doesn't expand truncated text).
- **No date line**: Teams' post time says when it started and the thread says when it recovered (its replies show
  their own time, `{{DATE(<UTC>, SHORT)}} {{TIME(<UTC>)}}` so each reader sees their own zone). The card, the email
  and the Workflow card have neither a "Since" nor a "Resolved" line.
- **Graph image**: the graph focused on the commitment, drawn by the app itself ([rendering.md](rendering.md); at most 2000 px wide, cut to the graph, a 256-color PNG with a "Powered by AzX" badge in the corner), in the Image
  theme setting's theme (one `url`; with `both`, the dark and light themes: `url` + `themedUrls`), `targetWidth: atLeast:Narrow`, expandable, with `altText`.
  - **Teams images** Embedded (the default, the bot's cards): the `url` is a `data:image/png;base64,…` URI of the
    image as drawn (cut to the graph, at most 2000 px wide, up to about 45 KB); Microsoft documents 1024 x 1024 for inline images, and Teams stores
    an embedded image at 800 x 400 whatever is sent (measured on Teams web: the card shows it about 580 CSS px wide and the
    image viewer stretches the 800 px, so it looks soft), while a linked image is shown at its full size and is sharp. With `both`, `url` is the dark image and `themedUrls` names only the
    Light one. The PNGs are kept in the images table (`hm_images`, by the hash of the PNG) and the card's record has their ids (`records.Images.DarkPic`, `LightPic`, only for cards that
    embed; `Moment` is the timeline's image) so redraws and restarts keep them. The image urls together stay under 1 MB (`card.MaxEmbeddedURI`): over
    it the light image is left out, then the image, with a line on the card and a Diagnostics warning. No storage
    account is needed.
  - **Linked**, and always a **Workflow link's** card (Teams Workflows take 28 KB at most): uploaded to the alert
    images storage account (`<date>/<model>-<entity>-<time>.png`, private container, read-only SAS link for 365 days),
    full size. Without the storage a Workflow card says "a Workflow link can't carry the image; set up the image
    storage". The images are uploaded only while a destination shows a link (a Linked setting, a Workflow link) or the
    enriched alert needs its stable image.
  - A notification whose graph hasn't changed reuses the card's images. Drawing takes about 60 ms; reading the graph and the upload take longer.
  - Delivered while the images are drawn ([rendering.md](rendering.md), `pkg/engine/notify/delivery.go`): `notify` starts a
    notification's images in the background and waits up to 20 s; a card whose images are ready is posted in
    that call. Otherwise it answers 503 ("the card's images are still rendering"), and Grafana sends the
    notification again on its next flush (a check interval later; it doesn't retry a webhook within a flush), which
    posts the card once they're done, or without the graph after 2 minutes (`imageLimit`). One drawing per
    notification; a newer notification of the group (a resolve after its firing) replaces an older one still
    in progress. A muted, held-back notification, the Notifications switch off and the Draw images setting off answer at
    once, as without images. The watcher's and the mutes' redraws draw on their own.
  - A failed drawing or upload posts the card without the image and a small status line ("Graph not shown:
    drawing the graph failed"); the error is in Grafana's log, and the images, with their errors, are
    in the Diagnostics page's Rendering tab.
  - The app's **Draw images** setting off: nothing is drawn or uploaded, the card has no Image element,
    and no status line.
- **Nested entities**: the card has one image along the failing path. The app asks the datasource's `graph` query
  for the entity with `expandNested` (as its service account, `graph.ReadFailing`): every Degraded or Unhealthy
  nesting entity below it shows the entities of its model (`healthmodels.ExpandNested`, up to the **Nesting depth**
  setting, default 4, then one "+N more" card); healthy ones stay one card. The image is drawn from the same
  graph. Connectors across a model boundary are dashed; no card names its model. A model nested in several places
  of the image is opened once, at the alerted entity if it nests it, else at the nearest place; every other
  place is one closed card with a **Nested** mark (the full copy has **Shared**), so the failing path is complete once and the image stays small.
- **Cause line**: the text line is the cause, not the alert's description (for a nested entity an internal name,
  `nestedhealthmodel-<entity>`): "Cause: Baskets, via Checkout
  requests › Gateway › Orders › Basket backend", the entity's own description after a colon when it has one, and ", and N
  more" for further failing entities; "Cause: Error rate signal" for the entity's own signal (`graph.Failing`, kept in `card.GraphImage.Cause`; Teams, email and the enriched
  alert read it through `noticeState`).
- **Mentions and mode badge**: a firing card has its mentions at the right end of the cause line, the description
  (`causeRows`, the tags of `Notice.Notify` as one right-aligned TextBlock, so a mention costs no extra line); stacked
  under the cause at narrow, so a mention wraps and is never cut, and at very narrow several tags are one per line (`mentionLines`), so none breaks inside or reads as one run; more than two tags, or a long description,
  are under it at every width; a card without a description has them in a line of their own. A card that no longer
  fires has the same cause rows first in its collapsed details (`causeRows`: the cause as it was while the card fired and the tags at its right end or under it, by the same rules) and nothing at the right of its header row.
  The cause is kept in the card's record (`Timeline.Cause`, set from `card.CauseOf` on every notification that fires)
  and drawn again through `Notice.Cause`, so it survives a restart; a card that never fired has no cause row.
  A card without mentions has none of this. The tags are the ones the card's first post mentioned (`Timeline.Notified`), kept on every redraw, also after it resolves or is acknowledged (an update doesn't notify), until the chat refuses one on a redraw: the card is drawn without them (`card.ErrTagsDropped`) and forgets them. The model and its owner team are not on the card
  (the alert label `owner` is for the enriched alert and the email). A copy has a small eye and one muted phrase in the header row (before Azure's state and the severity, so a
  resolved card keeps its height): **Following · read-only** (`card.CopyLabel`). The cards of the owner and of a team that acts on the entity have no mode at any width and in every state (`cardState.mode` still tells Owner, acts on and follows apart; `shownMode` is what the card and the email say); at Narrow and below its row under the title holds only the badges, and there is no row when it has no badges. The email's Model row has an Owner row after it, and its buttons line ends with the
  mode word of an Assigned or Following card. The buttons are the card's own actions, as before.
- **The Following copy** (`Notice.Follow`, `cardState.follow`): the same content as the card, plus the
  Following badge (`Following` only marks the copy), and only the Health model, the
  alert and Mute links: no Acknowledge or Resolve. Its record, mute and held notification are its own: its group is
  `TeamGroup(FollowTeam(team), group)`, `team:follow:<team>|<model>|<entity>`. It starts from a firing notification
  the subscription's filter admits and is updated by every notification of its group; a copy through a Workflow link is
  posted anew per change once started. Its thread lines are the card's (`PhaseLine`, `Timeline.Step`). It never gets a
  Resolve token, so the Resolve page refuses a pasted link of a copy ("this is a Following copy; it closes with the
  card"). A copy has a Mute (Unmute) link, as a menu item of the alert link: the Mute page is scoped to the following
  team (its members) and quiets only the copy. Closing the card with Resolve closes its open copies in the same write
  (`closeCopies`; the watcher redraws them), and a pasted link of a message in a follow-only channel is answered as a
  copy even without a record.
- **Buttons**: split buttons (`Action.OpenUrl` with `menuActions`, catalog icons through `iconUrl: "icon:…"`): a
  click takes the Grafana path, the dropdown the Azure ones.
  - Always: [Health model ⌄ Health model in Azure].
  - While firing: [Acknowledge ⌄ Alert in Azure, Mute]; once acknowledged or without `azure_alert_id`: [Alert in
    Azure ⌄ Mute]. While muted the item is Unmute; a resolved card with a timed mute still holding has Unmute in
    its details.
  - The "can't read Azure" card: Alert in Grafana (the errors rule).
  - Bot cards: Resolve in the dropdown while firing ([Resolve](#resolve-a-card-left-open)). Workflow cards can't be
    updated, so have none.
  - Acknowledge opens the app's Acknowledge page, `/a/azxmod-healthmodels-app/acknowledge?alert=<ID>` (the
    datasource's `acknowledge` resource, see `docs/contributing/architecture.md`); Mute the app's Mute page (below).
  - Teams drops links whose address has both encoded slashes and `&`: the model and Acknowledge links have only
    slashes (the alert ID is the Acknowledge page's only parameter), the Mute link neither (`mute?card=<key>`). Azure links carry the tenant (`#@<tenant>/`).
- **The "can't read Azure" card** (`card/readerror.go`) has the entity cards' layout: ErrorCircle and the heading, a
  cause line (`ReadErrorCause`: sign in, permission, reach, else none), and the error (`ReadErrorDetail`: without
  the query prefix and the address schemes; Markdown-escaped, so no link) in the details behind the header's
  chevron. The thread line and the email use the same sentence. When the error fires within `ReopenWithin` (30 min,
  `notify/reopen.go`) of the card's resolve, `postOrUpdate` records the card open and stale, then updates it back to
  firing; its thread says "<cause> again" when the cause is the one the card had (`Timeline.ErrorCause`), else the new
  cause. It reads the card's record (Resolved, At, not Closed), so it holds across a restart. A card closed with
  Resolve is not reopened, and entity cards are not reopened. The reopened card keeps what it mentioned (one
  incident: no one is mentioned again), and a mute on the group still applies to the reply (the open card is updated,
  the reply is held back).
- **Muted line**: under the cause (on a resolved card, in its details), "Muted until <time> by <login>:
  <reason>" or "Muted until it recovers by …", with the AlertSnooze icon.
- **Resolved cards collapse** to one line, the header, with a chevron at its right end (after the mode, the state and
  the severity) that opens the details: two Columns (`toggleColumns`) holding an `Icon` ChevronDown (action title
  "Details") and ChevronUp ("Hide details"), each with a `selectAction` `Action.ToggleVisibility`, client-side, the same
  at every width; the same rules at every width on every card. The header is the title (and, on a resolved card, the Details chevron). From the standard width the mode and the badges are in it, after the title; at narrow and very narrow they are one row directly under the title (`metaRows`), above the cause, so the title keeps the line; the mode is its icon and word at narrow and its icon only at very narrow, so the row always fits on one line. A resolved card is one line down to narrow (at narrow the mode is its icon only, then the severity, then the chevron); at very narrow it is the title line with the chevron and, under it, a small row with the mode icon and the severity. The cause, then the mentions, follow on a firing card (`causeRows`) and begin the details of a resolved one. The graph, the status line and the buttons
  (an `ActionSet`) are in the hidden container; the card has no card-level actions then.
- Every bot message (card, update, thread reply) has a plain-text `summary` on its activity, the Bot Framework field for
  the text that stands in for attachments: the card's heading, or a reply's lines joined with " · " (`card.ThreadSummary`).
  Teams' Activity feed and toasts show it instead of "Card". `speak` and `fallbackText` are the card's spoken and fallback text.
- Test cards (`plugin/tools/card`) are titled "TEST · …", labeled `test=true` and stored under their own
  `test|…` group key.
- Samples for the Designer or the Adaptive Card Previewer: `teams-app/samples/*.json`, written by
  `UPDATE_CARD_SAMPLES=1 go test ./pkg/app -run TestWriteCardSamples` (images embedded as data URIs).

## Senders

The notifier (`pkg/engine/notify/notify.go`, `pkg/engine/notify/watch.go`) posts through its channels by kind (`pkg/engine/notify/card/channel.go`; each kind gets every card):
it hands over the content and the channel renders it ([chat-platforms.md](chat-platforms.md)). The one kind today is `teams`: the bot or
the Workflow link (`pkg/engine/channels/teams/teams.go`).

- **Teams bot** (`pkg/engine/channels/teams/teamsbot.go`, `pkg/engine/notify/records`), when the app plugin's settings `teamsBotAppId`, `teamsBotTenantId` and
  `teamsBotAppSecret` are set (`.env` `GRAFANA_TEAMS_BOT_*`), to each team's channel (its owner settings, [alerting.md](alerting.md#owners-who-gets-a-card-pkgenginenotifyroutesgo-pkgengineownership-pkgplatformaccess)):
  - Bot Connector REST API. Token: client credentials, scope `https://api.botframework.com/.default`.
    `POST {serviceUrl}/v3/conversations` with `isGroup` and `channelData.channel.id` returns `{id, activityId}`;
    `PUT …/v3/conversations/{id}/activities/{activityId}` updates the card.
  - One card per incident, updated until it resolves; a new incident after the resolve posts a new card.
  - The cards are remembered per channel kind and team group (`teams|team:<id>|model_id|entity`, or `teams|team:<id>|DatasourceError`) in
    the plugin's state (the plugin's database; `pkg/engine/state`) with the
    last notification, compact, and its images' links, so a restart still updates and the watcher and muting can
    redraw. The mutes are in the same table. Each card's reference is its kind plus the channel's own reference
    (`{"kind":"teams","ref":{"conversationId","activityId"}}`); updates, thread replies and the watcher go to that
    kind's channel. A post's intent is written before it ([alerting.md](alerting.md#survive-a-stop-pkgenginestate)).
  - 429/503 are retried after `Retry-After` (3 attempts). Send-only: no messaging endpoint, Grafana stays
    private.
  - The Teams app package is in `teams-app/` (see its README). Microsoft Graph can't do this: application
    permissions only post channel messages for migrations and only edit `policyViolation`.
- **Workflow link** ("Send webhook alerts to a channel"), an owner's own (its owner settings; kind `workflow`): posts only, can't
  update or reply. 28 KB per message.
- A failed Teams post answers 502: Grafana logs "Notify for alerts failed" and sends it again on its next flush.
  The app's 503 while a card's images are drawn is logged the same way; the examples' heartbeat alert leaves it out.
- The bot and the images storage are the app plugin's settings (`jsonData` and `secureJsonData`),
  provisioned from the environment with `managed: true`, so the Configuration page shows them read-only
  ([settings-and-ownership.md](settings-and-ownership.md)). Each owner's channel or Workflow link is an owner setting
  (the state).

## Thread and watcher (bot only)

- **Thread** (`PhaseLine` and `Timeline.Step`, rendered by `AdaptiveThread`; Bot Connector "Reply to activity"): names
  entities only, in Azure's words (a nested entity is an entity too; the model's name is only in the card's meta
  line). One reply per moment: its lines are one per change, a state icon (as the card's), the entity and its new state
  word, the time under them: "AI service  Unhealthy", "Chat  Unhealthy", "Lookups  Degraded", "Chat  Healthy · 26 min"
  (the card's entity on recovery, counted from when the card opened). Lines are for the card's entity and for the
  **failing ends** of what it depends on (the cause: failing entities with nothing failing below them, through
  relationships and nesting); entities on the path between, and every entity that recovers, say nothing. People's
  actions have the same shape ("Chat  Resolved by <login>: <reason>"). A flapping end (three changes within 10
  minutes) is told once, when its window closes: "Lookups  Degraded ⇄ Healthy · 4× in 10 min". A muted card gets no
  replies. No link back to the card: Teams handles a message deep link differently by where the reader is. A failed
  reply is only logged.
- **Timeline** (`card.Timeline`, on the card's record, so a stop loses nothing): the ends the thread last said, the
  signature of the failing path the card was last drawn with and when, the last reply (time and text; the same reply
  within the minute is skipped), the open flapping windows and the lines waiting for their minute to end: what the
  watcher sees waits until the minute is over, unless the card's own change comes first, which takes them into its
  reply, so one moment is one reply (`Timeline.Release`). The next evaluation compares against it, so a cause
  change made while the plugin was stopped is one reply, an open flapping window is closed with its one line, and a
  redraw that was due is done.
- **Watcher** (`pkg/engine/notify/watch.go`, `pkg/engine/notify/graph`): Grafana only notifies when the commitment's own Azure alert
  changes, so every `checkInterval` the app reads each open card's expanded graph (`Renderer.Of`) and compares its
  failing path with the timeline. A change is one reply; a changed path draws the card again (the new Cause line and
  image), at most every 3 minutes. The notification path takes the same step with the graph it read for the
  image, so the card's own change and the path's share one reply.
- The watcher's replies need real changes in the model: `stack/models/azure/signals.sh report orders-api Unhealthy` while a
  Checkout card is open (the test model).

## Resolve a card left open

A card closes when Grafana sends the resolve. It stays open when that never comes or isn't heard: the alert rule was
deleted or paused, a silence swallowed the resolve, it's a test card, or the plugin lost its state (a lost volume,
an old backup) and no longer knows the message. **Resolve** on the card closes it in every one of these cases, because
the card carries what the plugin needs. It's for bot cards: a Workflow card can't be updated. A firing card has the
button; a resolved one is already closed and has none.

**The link.** Resolve opens `/a/azxmod-healthmodels-app/resolve?c=<token>`. The token is `<claims>.<signature>`, both
base64url (no slashes, no `&`, so Teams keeps the link). The claims are the card's key in the records (the channel
kind and the team's group: `teams|team:<id>|model_id|entity`, or `…|DatasourceError`) and the channel's reference to
the message (for the bot `conversationId` and `activityId`; the notifier keeps it opaque). The signature is an HMAC
(`card.Signer`) whose key is derived from the bot's app secret. The secret is a plugin setting, so it survives a lost
state; a link signed with an older secret is refused (the page says so). The fake chat channel has no secret and
signs with a fixed string.

**Its message ID.** Teams gives the message its `activityId` only when it's posted, so the card is posted without
Resolve and updated with it right away. The post's record is stored first with `stale` set and cleared after the
update, so a failed update or a stop in between is redone by the watcher (`redrawStale`, each round, from the stored
record). The same mark covers a closed card not yet redrawn. Every later update of a firing card draws the link again,
from the record's key and reference (`Notifier.draw`).

**The page** checks the signature, that the channel is one of the owners' (`card.Locator`: the conversation is in the
team's channel) and that the user may act for the team (as for Mute: org Admins and the team's members, `access.go`).
Then it reads whether the card's alert still fires. The source is the datasource's `firedAlerts` query for the group's
model, the one the alert rule runs (`features/resolve/fired.go`), not Grafana's Alertmanager: that is empty until the
rule's next evaluation after Grafana starts.

- A model's card fires while the query lists the group's entity. A model counts as gone only when the model list is
  complete (the `modelList` frame's `meta.custom.partial` is unset: no source failed) and lacks it.
- The "can't read Azure" card fires while the query fails, and has stopped once it reads.
- If the query can't answer (it fails, or a source isn't ready and answers nothing), the page says it can't tell and
  offers nothing. It never closes on a guess.
- A test card has no alert in Grafana: it has stopped.

| What the page finds | What it offers |
|---|---|
| The alert has stopped, or no longer exists | **Resolve**: the card closes |
| The alert still fires, and the plugin has the card's open record | **Acknowledge** or **Mute**; no Resolve |
| The alert still fires, and the group has no record at all (state lost) | **Reconnect**: the plugin takes the card back |
| This message's record is resolved or closed | Nothing: the card is closed |
| The group has a record of another message | Nothing while it fires: the card was replaced |

"The card's record" is the group's record with the link's message reference. A resolved record of this message is
closed whether or not the alert fires: a new incident posts a new card, which a mute may hold back, and the page
doesn't reopen the old one. A record of another message means this one is an older card; Reconnect would overwrite
that record. Resolve on such an older message, whose alert has stopped, replaces it with a short card saying a newer
card replaced it.

- **Resolve with a record**: the record is stored closed and stale, the card is redrawn as closed (collapsed like a
  resolved card, heading "<commitment> closed by <login>", "Closed <time>" in the facts line), the thread gets "Closed
  by <login>; the alert had stopped", and the watcher leaves the record. If redrawing fails the page says the card is
  closed and its message is redrawn shortly (the stale mark makes the watcher do it).
- **Resolve without a record**: the plugin has nothing to redraw it from, so the message is replaced with a short
  closed card: "Closed by <login>. Grafana had no record of this card." It has no buttons.
- **Reconnect**: the plugin writes a record from the token (the channel reference, the group key) and the alerts the
  query lists, and redraws the card from them at once. From then on it's an ordinary open card: updated, watched,
  closed by the resolve. The card's links use the address of the group's last stored card, else the app's Grafana URL;
  the page sends none.
  - Nothing is looked up in Teams: the bot can't list a channel's messages (that's Microsoft Graph, with permissions
    we don't ask for), so the message's address comes only from a link someone used.
  - "Since" is the alert's `fired` label, else now. What lived only in the lost record stays lost: the last phase (the
    first thread line can't say what it was before), the old images, a mute (mutes are in the same file).
- A POST reads what fires first, without the notifier's lock (an HTTP read, up to a minute). Under the lock it checks
  that the group's record is unchanged since the read (`notify.Stamp`: same message, resolved or closed, last write)
  and answers 409 "the card changed, reload" if it isn't, then changes the record, so a notification can't land
  between. The redraw follows, from the record.
- The rule drops an alert before Grafana sends its resolve (the rule's evaluation and the group interval). The resolve
  of a card closed with Resolve posts nothing (`postOrUpdate`: the group's record is closed). A firing notification
  afterwards is a new incident and posts a new card.
- Never Resolve while the alert fires (a pasted link without a record is the one exception: nothing says what alert it
  was for): a closed card's group has no open card, so the next notification would post a
  new one, at the next change or after the 24-hour repeat (`repeatInterval`, `pkg/features/install/rules.go`), and in
  between nobody would see the problem.
- What it says goes into `cardState` and the thread lines, like every card change
  ([chat-platforms.md](chat-platforms.md)).

**Close a card by its Teams link.** The Resolve page without `c=` (also linked from the owner page) asks for a Teams
message link: "Copy link" on the card, `https://teams.microsoft.com/l/message/<channel ID>/<message ID>?…`. The channel
parses it (`card.Linker`; `teams.BotChannel.ParseLink`, strict: https, a Teams host, exactly that path, a channel ID and
a numeric message ID, no link to a reply). A card is a thread's first message, so the reference is the one the bot
stored when it posted: the conversation `<channel ID>;messageid=<message ID>` and the activity `<message ID>` (the
Bot Connector's create-conversation answer, and the fake channel's recorded refs). There is no signature: the link is
the user's input, so the checks are the gate.

- The channel must be one of the owners' (the same check as for the token).
- **The plugin has a record of that message** (matched by reference): it is the button's path, with the record's team
  for the permission, the `firedAlerts` check and the outcomes of the table.
- **No record**: the plugin can't know the alert, so Reconnect is not offered (no card key) and what fires can't be
  read. The page warns that, if the alert still fires, a new card comes with the next notification. **Close**
  replaces the message with the short closed card. Org Admins and the admins of the team whose channel it is may
  (`access.mayEditTeam`); plain members and the admins of other teams may not. A channel no owner has is refused for
  everyone.
