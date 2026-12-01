# Microsoft Teams cards

The AzX Health Models app plugin posts an alert card to your team's Microsoft Teams channel when a commitment turns
Degraded or Unhealthy, and updates the same card until it recovers. This page is for the people who read the cards.
To set the channel up, see [the Teams app runbook](../../teams-app/README.md). For the problems a channel can show and
their fixes, see [Teams cards: reference](ms-teams-reference.md).

Grafana posts the cards; Teams never calls Grafana. The card's buttons are links that open Grafana in the browser of
whoever clicks them, so that person must be able to reach Grafana (its address, VPN or IP allow list). Each card
carries its graph image inside it, or links it in the images storage, as the Teams images setting says ([below](#choose-how-the-image-comes)).

## What a card shows

From top to bottom:

1. **Heading**: the state's icon and a sentence such as "Checkout is unhealthy", in the state's color.
2. **Badges**: Azure's alert state, such as New or Ack (acknowledged in Azure), the severity, the incident's number (`#123`) and, when the alert fired again soon after recovering, **Flapping · 3×**. The card is updated in place on every flap; see [When an alert flaps](README.md#when-an-alert-flaps).
3. **Description**: what's wrong. A long one has a **More** toggle. It names the cause: the deepest failing entity
   the commitment depends on, such as "Cause: Baskets, via Gateway › Orders › Basket backend", or "Cause: Error rate
   signal" when its own signal fails; "and 2 more" when several fail.
   Under it, in the details, a small **Model: online-shop** line (a collapsed card hides it with the details).
4. **Mentions**: the tags the card mentions, if any, at the right end of the cause line. The card has no date: Teams'
   post time says when it started, and the thread says when it recovered.
5. **Graph**: the model's graph, focused on the commitment. The nested entities along the failing path are opened in
   the same image ([how to read it](#read-the-graph-image)). Select it to enlarge it. How many levels open
   is the **Nesting depth** on the plugin's **Images** tab (default 4).
6. **Buttons**: **Health model** opens the model's page on its Graph, with the alert's entity picked (**Open in dashboard** is on that page). **Acknowledge** acknowledges the Azure alert. **Timeline** opens the alert's [timeline](alert-timeline.md). Each
   button's arrow has more choices, such as **Mute** and the Azure portal.

When the commitment recovers, the card folds to its title line. The chevron at the right end of the title opens the details.

If the graph couldn't be drawn, the card says why, such as "Graph not shown: drawing the graph failed". The card is
posted anyway.

## Read the graph image

The image shows the model's graph as it is now. It is the graph on the dashboards, drawn for the alert: the entity that
fired is in full color, the rest is dimmed. Teams and email show the same image. Names are drawn in Latin, Greek and
Cyrillic letters; any other character shows as a **?**.

| You see | It means |
| --- | --- |
| The model's graph, root at the top | Each card is an entity. A line runs from an entity to each entity it depends on. |
| The failing path opened into nested entities | An entity that nests another model shows that model's entities below it, as far as the failing path goes, up to the **Nesting depth** setting. |
| An alert on an entity that is not a commitment: the entity with a blue ring, what depends on it above, its failing path below | The ringed card is the alerted entity. Above it you see its chain of ancestors up to the model's root and, on top in dashed frames, who is affected in other models: the commitments that depend on an entity nesting it (or its model), or that model's root when it has no commitment. Below it you see only the failing path down to the cause. Every card is at full strength. A row above of more than five cards shows the commitments first, then the worst states, and ends with a gray "and 12 more, 2 unhealthy" card that only counts the rest. The image shows at most three rows of ancestors, one row of other models and four failing ends. |
| Full color on the alerted entity, what it depends on and its path up to the root; the rest dimmed | Look at the bright part first. The dimmed part is the rest of the model. |
| Green, amber, red or gray cards, lines and badges | The health state: Healthy, Degraded, Unhealthy or Unknown. A gray badge with a question mark is Unknown. |
| An icon and the entity's title | The kind of entity, or the icon of its resource type. The root has a heart. |
| A circle with a check, an exclamation mark or a cross | The state in a word, as the card's color says it. |
| A circled arrow beside the state | The impact: one arrow is Limited, two arrows are Suppressed. Standard has none. |
| **99.4/99 %** under the title | The share of the last 24 hours the entity was healthy, never rounded up and as precise as the objective (at least one decimal), against its health objective as it was set. It is red when the objective is missed, and **–** when nothing is known yet. |
| A resource type such as **App Service** | What the entity is. An entity with an objective shows the objective instead. |
| A warning badge with a number, top left | The entity's signals that fail now, in the color of the worst one. |
| The model's name at the top left, then the tenant after a dot when the models have two or more tenants | What the image shows: **online-shop · Production**. The tenant is the name set under **Settings** > **Tenants**, looked up each time the image is drawn. A long caption is cut with an ellipsis before it reaches the badge. |
| A red bell with a number, top right | The alerts firing on the entity now. An alert that has ended isn't counted: the image shows what is happening now, and the graph on a dashboard shows the alerts of the whole time range. |
| A blue **Maintenance** pill | The entity is in a maintenance window. Its state keeps its real color. |
| A small wrench inside the card | A maintenance window left part of the last 24 hours out of the entity's objective. |
| Dashed lines | The line goes to an Unknown entity, to an entity that nests a model, or from one model into another. |
| Lines with long dashes and a "Limited" or "Suppressed" label | The entity at the lower end has that impact: Limited turns its Unhealthy into Degraded for its parent, Suppressed passes nothing. A Suppressed line is faded. |
| Red and amber lines on top of green ones | The lines to failing entities stay visible. The green lines are lighter. |
| A small arc where two lines cross | One line hops over the other. The lines don't meet. |

## Choose how the image comes

The **Teams images** setting (**Configuration** > **Teams** tab, [Settings](../settings.md#the-settings)) sets how
the bot's cards carry the graph image. Grafana Admins change it.

| Choice                 | What the card does                                                                                                                  |
| ---------------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| **Embedded** (default) | The image is part of the card (a `data:` image), about 45 KB. It needs no storage and always shows, but Teams keeps it at 800 pixels wide. |
| **Linked**             | The card links the image in the images storage, with a signed link. Teams shows it at its full size (up to 2000 pixels wide).           |

Teams keeps a compliance copy of every channel message, with what is embedded in it, in the team's group mailbox. These
copies are in a system folder that doesn't count toward the mailbox's 50 GB quota. Each update of a card also keeps the
card as it was before. Those earlier versions go to the mailbox's Recoverable Items, which has its own quota. To keep a
busy channel's history bounded, set a [retention policy for Teams channel
messages](https://learn.microsoft.com/purview/retention-policies-teams) in Microsoft Purview.

Teams keeps an embedded image at 800 pixels wide, so it looks soft when you enlarge it. A linked image keeps its full
size and stays sharp. Choose **Linked** for sharp images where the images storage is set up. It also keeps only a link in
the message. **Linked** is dimmed until the [images
storage](../hosting/rendering.md) is set up on **Configuration** > **Images**.

A team's **Workflow link** always shows the link, whatever the setting says: Teams Workflows take messages of 28 KB at
most, and an image doesn't fit. Without the images storage its cards have no image and say "Graph not shown: a Workflow
link can't carry the image; set up the image storage", and Diagnostics lists the team's last card.

Microsoft documents 1024 x 1024 pixels, 1 MB, PNG, JPEG or GIF for an inline image of a bot's message
([inline images](https://learn.microsoft.com/microsoftteams/platform/bots/how-to/agents-inline-images)), and about 100 KB
for the message without its images ([limits](https://learn.microsoft.com/microsoftteams/limits-specifications-teams)).
The plugin sends a 2000-pixel image. Teams stores an embedded one at 800 pixels, and shows a linked one as sent (mobile can't enlarge it).
With **Both** images themes the card carries the dark image and, as its light variant, the light one. The image
data of a card stays under 1 MB: over it the light image is left out, then the image itself, and the card says
"Graph not shown: the image is over Teams' 1 MB limit for embedded images". Diagnostics lists the team's last card
until one with its image is delivered. A card posted before the setting changed keeps its image the way it was
posted until it is drawn again.

## Threads

With the bot, each change gets a line in the card's thread: an icon, the entity and its state change with the severity ("Checkout  Degraded (Sev2) → Unhealthy (Sev1)"; a severity that stayed shows once). Changes in the same
minute share one reply (a change the bot sees below the commitment can wait up to a minute for the commitment's own).

- "Chat  Degraded (Sev2) → Unhealthy (Sev1)", "Chat  Unhealthy (Sev1) → Degraded (Sev2)";
- "Chat Acknowledged";
- "Chat Healthy · 40 min" (how long the card was open).

The bot also follows what the commitment depends on. Every check interval it reads the entities below the commitment,
nested entities included. It adds a line for the entities that fail with nothing failing below them (the cause), such as
"Storage account Unhealthy", and for their recovery. Entities on the way, and all the others that recover with them, get
no line. An entity that changes state again and again is told once, as "Lookups Degraded ⇄ Healthy · 4× in 10 min".
The card names the cause too ("Cause: Storage account, via Orders"), and is drawn again when it changes, at most every
3 minutes.

## Mentions

A team can have its cards mention Teams tags, so the people behind a tag are notified, for example `@oncall` when a
commitment goes Unhealthy. Set them in the team's settings, in the **Mentions** box:

1. In the **Notifications** box, paste the channel's link (**Copy link** in Teams) in **Teams channel** and select **Save**. The link names the Teams team the tags
   are read from.
2. In **Mentions**, **Add a tag**. The list is the tags of the channel's Teams team, read when the box opens. Without the channel's link the box says so and **Add a tag** is disabled.
3. For each tag, choose per state, Unhealthy and Degraded, **Off**, **Once** or **Every change**, then **Save**.

| Rule         | The tag is mentioned                                                                      |
| ------------ | ----------------------------------------------------------------------------------------- |
| Off          | never in this state                                                                       |
| Once         | the first time the card reaches the state: on its first post, or in the next thread reply |
| Every change | at each reply in the thread while the card is in the state                                |

Each tag can be limited to models: in the **Models** picker under the tag, choose the models whose cards mention it. Without one, the tag is mentioned on every card of the team. A team that owns `prod-commitments` and `stg-commitments` can mention a delivery group on the first only. The settings file and the settings API set mentions as code, with the tag by name and the models by name or pattern ([settings file](../settings-file.md#mentions), [API](../settings-api.md#mentions)); the box is then read-only.

The first mention is in the card itself, at the right end of its cause line: a click on it in Teams' Activity opens the card. When the card is first posted
in a state with a rule, its mention is in that post, and the opening reply that tells the cause mentions no one for the
same state. Later changes mention in thread replies by the rules, and the card then shows those tags at the right end of its cause line too, as if it had been posted in that state (the reply notifies; the card's update doesn't). The Activity entry reads like the card's title
("Checkout is unhealthy"), and a reply's like its lines ("Checkout  Degraded (Sev2) → Unhealthy (Sev1)"). When the card recovers, its details start with the cause line the open card had ("Cause: Web frontend") with the tags its first post and its replies mentioned at its right end (under it on a narrow screen), as a record of who was told; the update doesn't notify them again. A recovered card, a copy, a muted card
and the replies about what people did (acknowledged, muted, resolved) mention no one.

Limits of Teams, which the plugin keeps:

- Standard channels only, through the bot. A team that posts through a Workflow link can't mention; its settings say so,
  and so does Diagnostics.
- A Workflow link posts each change as a new card and holds nothing back: when an entity still fails
  without an alert for its state, its card says "Recovered" instead of "No alert for its state". The bot's card says the latter.
- At most 10 tags per message, and for each thread 2 messages with mentions in 5 seconds and 5 in a minute. A reply
  that comes less than 12 seconds after one that mentioned goes without the mention.
- The Teams app needs its optional permission to read tags: update the app in the team if the box says it can't list
  them ([Permission for mentions](../../teams-app/README.md#permission-for-mentions-optional)).

A tag that was deleted in Teams, or a channel that takes no tags (shared or private), doesn't hold the card back: it is
posted without the mention. The team's last delivery says why, and Diagnostics lists it until a mention is delivered.

## When a card appears

A card arrives once, with its graph, within a few seconds of Grafana's notification: the plugin draws the image
itself. See [Graph images](../hosting/rendering.md).

## Copies for teams that follow

A team that follows a model gets a **copy** of each card in its channel ([Follow a model](owners.md#follow-a-model)). It
shows the same heading, state, badges, facts, graph and nested entities as the card, and a small eye with **Following · read-only** in its header (the cards of the owner and of a team that acts on the entity have no mode).

A copy has **Health model**, **Timeline** and the alert's link, with no menu: no **Acknowledge**, no **Mute** and no
**Resolve**. A copy is updated in place
like a card and gets the same thread lines, including what the commitment depends on. It closes when the card's alert
resolves, and when someone closes the card with **Resolve** while the alert fires. A team that follows through a
Workflow link gets a new post for each change once the incident's copy started, and one for the resolve; an incident
whose copy never started posts nothing.

A copy has a record of its own. Nothing a following team does touches the card. Pasting a copy's Teams link into the
Resolve page answers that it is a copy and closes with the card; the page says the same for a message in a channel
that only gets copies, even when the plugin has no record of it.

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
shows: "Resolved by <login>: <reason>". See [the alert drawer](../views.md#the-alert-drawer).

Closing a card that Grafana lost, and the Resolve link's rules: [Teams cards: reference](ms-teams-reference.md#close-a-card-by-its-teams-link).

## For developers

The card is the package `pkg/engine/notify/card` and the Teams channel `pkg/engine/channels/teams`; read them with
`go doc ./pkg/engine/notify/card` in `plugin/`. `go run ./tools/card firing` (in `plugin/`) posts a test card through the plugin in seconds
(its title starts with "TEST"); `go run ./tools/card resolved` closes it, and `go run ./tools/card -h`
lists the other cards. A test card nobody resolves closes after 24 hours. Design notes: [Teams card](../design/teams-card.md).
