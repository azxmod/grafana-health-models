# Model ownership

One accountable owner per model, the teams the owner subscribes to its entities (a subscription has a kind: Assigned gets
the cards, Following gets read-only copies), and each team's own settings
([settings-and-ownership.md](settings-and-ownership.md) is the map of
the settings). Stages 1 (owner and the teams that act on entities), 2 (the teams that follow, in Teams) and 3 (contact points) are built. The packages and the
build stages are at the end. A team's role in a model is one of Owner, Acts on or Follows (the stored kinds are `assigned` and `following`): the settings pages say the role in words, a copy's card header says "Following · read-only" and the other cards say nothing; the user page is [Who gets a card](../notifications/who-gets-a-card.md).

## Why

Today any team admin can claim any model or some of its entities, in the team's settings. A team that claims the model
also gets to change the model's settings. Three things are mixed together:

- **Accountability**: who answers for the model and may change it.
- **Subscriptions**: which team gets the cards of which entities, and in which kind.
- **Preferences**: how a team wants its own cards (channel, default model).

And one thing is missing: a team that only wants to **follow** a model (an observability or operations team) has no
way in without claiming ownership, which would put it in the cards' routing.

## Roles

| Role | Who | Decides |
| --- | --- | --- |
| Model owner | One Grafana team per model | The model's settings, which teams act on or follow which entities; maintenance on the model. Gets every card of its model, whether or not a team acts on the entity |
| Acting team | A Grafana team the model owner chose to act on some entities (kind `assigned`) | Nothing about the model; gets those entities' cards (Acknowledge, Mute, Resolve) and acts on them. Today's responsibility |
| Following team | A Grafana team with kind `following` | Nothing; gets read-only copies in its Teams channel, filtered as it likes (by email: stage 3) |
| Team admin | A team's admins | The team's settings; take an unowned model for the team; make the team follow a model and end it |
| Team member | A team's members | Mute the team's cards, schedule maintenance on the team's entities, acknowledge the alerts of a model it acts on something in (the alert details name the model, not the entity) |
| Grafana Admin | Org role Admin | Plugin settings; reset or set any model's owner; everything else too |
| Everyone | Viewer | See everything; star favorite models and choose their own default model |

**Post alert cards doesn't depend on the owner.** It is on by default for every model, and no owner change switches it:
not a take, a set, a release or the owner team being deleted. Without an owner only a Grafana Admin changes the switch;
with one, its team admins and Grafana Admins. A model with no owner posts to its acting and following teams only; an
alert no team receives posts nothing and is a Diagnostics line naming the entity.

## The process

0. **Grafana first**: an Admin creates the Grafana teams and makes people team admins (Grafana's team Admin
   permission). A team without a team admin can only be set up by a Grafana Admin.
1. **A model appears** (a new Azure Monitor health model the datasource can see, or a new custom model file). It
   has no owner and posts to the teams that act on or follow its entities, if any. The Models page lists it under **No owner**.
2. **A team takes it**: one of its team admins takes the model for the team, in the model's settings or from **Needs an
   owner** (a team picker when they admin several teams). First come; a model that has an owner can't be taken by
   another team. Its members see the model on their home page.
3. **The owner sets it up** in the model's settings: the alerts source, the
   subscriptions (Assigned) and, if needed, **Notifications** off.
4. **Teams set themselves up** in their team settings: the channel or Workflow link first (before anything can reach
   them or subscribe them), then the default model. Their subscriptions are listed there, read-only.
5. **Running it**: the owner gets every card and each Assigned team gets its entities' cards too, in its own channel (one card for a team that is both); Following subscribers (stage 2) get copies; members mute,
   acknowledge (model-level), schedule maintenance on their entities; the owner schedules maintenance on the model.
6. **Changes**:
   - The owner's admins remove the owner, or a Grafana Admin resets its owner: back to unowned, under
     **No owner**. The subscriptions and the notifications switch stay. An Admin setting a new owner directly keeps the
     settings.
   - The owner team is deleted in Grafana: the model is back under **No owner**; the switch stays.
   - A subscribed team is deleted: its entries go. (Built: the entries go silently; the model page
     doesn't yet list which entities lost their team.)
   - An entity leaves the model: its entries are flagged in the model's settings and the team settings, never dropped silently.

## What alerts

The model owner decides, per model, as today:

| Source | What raises a card | Tuned |
| --- | --- | --- |
| Azure alerts | Azure Monitor's own alert rules on the model | In Azure, on each entity: which states alert and with which severity. Every alert Azure fires is delivered. Acknowledge works |
| Grafana alerts | The entity's state: Degraded or Unhealthy, for the entities that define alerts | The same per-entity alert configuration: Azure's own for an Azure model, the `alerts:` of the entity in a custom model's file. The only source for custom models |

The source says where the alerts are defined. The owner and the Assigned teams get everything the model alerts on. Only Following subscribers filter.

## Subscriptions with kinds

The owner subscribes a team in the model's settings: a box per team with the entities ticked in the model's graph (Edit,
Remove, **Add a team**), the editor the owner page has today. Only the model owner's admins and Grafana Admins change
them. Each subscription has a kind and the time it was last changed.

**Assigned** (built) is today's responsibility. The team gets the cards of exactly the ticked entities, with Acknowledge,
Mute and Resolve, and the routing goes to it instead of the owner. Nothing passes down the graph, because the model
already passes problems up: when Storage account goes unhealthy, Checkout rolls up to unhealthy, so the team
subscribed to Checkout gets the Checkout card, and the watcher replies in its thread when a dependency changes. A team
that should also get Storage account's own card is subscribed to it too.

- Several teams may act on the same entity; each gets its own card.
- Entities no Assigned team covers are the owner's. That's normal; nothing flags it.
- The team's settings list its subscriptions: model, entities, kind, the date it last changed ("set by <owner team>" is not
  built: subscriptions keep `at`, not who). Assigned rows are read-only there.
- **A team with no channel or Workflow link can't be subscribed** (the picker says why), and one that loses its
  channel doesn't count for routing, unless its subscription has a channel for the model: its entities' cards go on to
  the owner, and both pages flag it.

**Following** is the read-only copy described below.

## Following subscriptions (built)

A team follows a model, or some of its entities, to watch its health without taking part:

- **Who**: the team's admins in their team settings (**Follow a model**: the model with all entities or ticked entities, the
  filter, a channel), or the model owner's admins and Grafana Admins in the model's settings (**Add a team**, kind Following).
  Either side can end it. No approval: a subscription changes nothing for anyone else. Several teams may follow the same
  thing. The backend decides: a team without a channel can't follow, the team's settings can't change an Assigned subscription.
- **What it gets**: a copy, not the card: the same state, graph and updates, naming the Assigned teams and whether
  the card is acknowledged. In Teams it's posted to the team's channel (or a channel chosen for the subscription)
  and updated in place with the card's thread lines, without Acknowledge or Resolve (links to the model and the
  alert, and a Mute that quiets only the copy). By email, through the team's contact point: one message when it starts, one when it ends (its enriched alert, marked as a copy).
  A team that follows through a Workflow link gets a copy posted anew per change, as its cards are.
- **Its filter**: everything, Unhealthy only, or commitments only. The filter decides whether a copy starts; an open
  copy gets every update and its end, whatever the state.
- **It doesn't interfere**: it never takes a card from anyone and never stops the fallback to the owner; muting a copy
  only quiets the copy. `Route` and `Copies` are separate functions: a Following subscription is invisible to `Route`.
- **A copy is its own message**: its group is `team:follow:<team>|<model>|<entity>`, so its record, mute, held
  notification and thread are its own, never shared with the acting card. It is drawn from the card's content plus a
  Following word in its header (who gets the card is configured, so the copy does not repeat
  it), stored with the record (`Following`) so the watcher redraws it the same way.
- **Resolve and Reconnect don't apply**: a copy has no Resolve link and the Resolve page refuses a pasted link of a copy
  ("this is a Following copy; it closes with the card"). It closes when its alert resolves, like the card.
- **Commitments only** reads the entity's `commitment` flag from the model's graph (the datasource's `graph` query)
  before the notification is sent; a graph that can't be read starts no copy for that filter until the next
  notification.
- **A channel per model**: either kind may carry a `channel` that replaces the team's Teams channel for that model's
  cards or copies (a Workflow-link team keeps its link for the other models).
- A team subscribes model by model; there's no "all models" switch.

## Settings, by who changes them

| Layer | Settings | Changed by |
| --- | --- | --- |
| Plugin | Connections, credentials, rendering | Grafana Admins |
| Model | Post alert cards, Alerts source; the teams (which entities, which role) | The owner's team admins (and Grafana Admins). The owner itself: taken or removed by the team's admins, reset or set by Grafana Admins |
| Team | Teams channel or Workflow link (where all its cards go, from every model), default model, contact point (email, pager, a webhook), mutes | The team's admins (mutes: its members) |
| Team, per model | A Follows row (what, filter, channel) | The team's admins; the owner's admins for an Acts on row and for any channel |
| Viewer | Own default model | Each user |

Teams never change model settings; the owner never changes a team's channel, contact point or default model. There is
no default owner: a model posts nothing until its owner switched notifications on, and
the switch is how a model in development or deactivated stays quiet.

## Who gets a card

1. The teams with an Assigned subscription covering the entity that can receive (channel or Workflow link set, or a
   channel for the model on the subscription: `Destinations.receives`, the one rule of `Route`, `Copies` and
   `ProblemsOf`).
2. Else the model owner.
3. Else nobody, which only happens for a model whose owner lost its channel: flagged in the model's settings and the home
   page.

Following subscribers (stage 2) get their copies on top, whatever the routing decided, through their filter.

## Who may change what

| Who | May |
| --- | --- |
| Everyone | See every page |
| Team members | Mute their team's cards; schedule maintenance on the entities their team acts on; acknowledge any alert of a model they act on something in (the alert details name the model, not the entity) |
| Team admins | Their team's settings and subscriptions; take an unowned model |
| The owner's members | Schedule maintenance on the model; acknowledge any of its alerts |
| The owner's team admins | The model's settings and subscriptions; remove the owner |
| Editors | Acknowledge anything; schedule maintenance anywhere (as today) |
| Grafana Admins | Everything; reset or set any model's owner |

## On Grafana OSS

The design uses only what Grafana OSS has: the three org roles (Viewer, Editor, Admin), teams with members, the team
permission Member or Admin (the team admins), and the app's managed service account reading them. What OSS lacks, and
what it means for whoever runs it:

- **No custom roles**: the model owner is a team, not a Grafana role.
- **No team sync**: Entra ID sign-in gives people an org role, never a team. Team membership and the team admin flag
  are kept manually, by Grafana's API (`scripts/dev/teams.sh` does it locally) or by Terraform. Someone maintains the
  teams.
- **Everything hinges on team admins**: a team without one can only be set up by Grafana Admins. The Owners page
  shows such a team as "Admins only" in its Admins column.

## Pages

The menu (in Grafana's Observability section) has Health models, Teams, Maintenance and Settings; Set up is the app's
root.

| Page | Shows |
| --- | --- |
| Set up (root) | A numbered checklist with a status per step (done, to do, n/a for the viewer) and a link: connect the plugin, Grafana teams and team admins, each team's channel, models with an owner and switched on, subscriptions, settings, day to day |
| Health models | A tile per model, worst state first: state, type, 24 h state strip, active alerts, commitments, owner and teams that act on it (No owner when none), Maintenance, Model settings, a star (a favorite); a click opens its dashboard. The tabs are Commitments and Favorites (starred tiles, each with a Default toggle) and Issues (one list; **Take it** for a model without an owner). The model's settings are a drawer on the Models page. Header: All models (the Models page), Plugin settings, Documentation, Refresh |
| Models | The same rows for every model, worst state first, with the Team, Tenant, Type and State filters on the box's top row |
| Model | Notifications (Owner: a team picker, a Grafana Admin names any team, a team's admin the teams they admin, clearing it asks first and releases; Post alert cards, on by default and locked without an owner unless the viewer is a Grafana Admin; the alerts source of an Azure model; one Save at the bottom right, the last change at the bottom left); Teams (**Add a team** in the title row, the owner's row without buttons, then a row per team: its name, the channel under it when it is not the team's own, "Acts on: …" or "Follows: … · filter", **Edit** and **Remove** (asked first)). A routing problem sits on the row that causes it: a team without a channel, an owner without one on the Owner row |
| Teams tab | Team, Channel (Teams channel, Workflow link or No channel), Owns, Acts on / follows ("3 act on · 1 follow"), Last change |
| Team | Who may change it, then Notifications (Email the members, Email, Teams channel, Workflow link, Slack channel, Contact point, Default model, one Save), Mentions, Models (the same rows and dialog as a model's Teams box: Owner, Acts on, Follows; **Add a model** in the title row), Mutes, the Resolve link |
| Resource types (Admins) | The catalogs of resource types, their names and icons |

Each box on the Model and team's settings show "Last change: notifications off by admin, 1 Nov 19:58".

## Data

Resources: `GET`/`PUT model?id=` (settings and subscriptions, each part optional), `PUT teams/{id}/follow`
(`{"modelId", "subscription": {all, entities, filter, channel} | null}`: the team's admins set or end the team's Following
subscription on one model) and `POST model/owner?id=` with `{"action": "take" | "release" | "set", "team": "<ID>"}` (`release` is the page's **Remove**).
A subscription's `channel` is a Teams channel ID; a pasted channel link is accepted and stored as its ID
(`teamsChannelID` in `pkg/app`, `parseTeamsChannel` in the page).
Every change records `lastChange` on the model ("Platform team follows", "Platform team stopped following",
"subscriptions") and logs one Info line.

In the state's operations:

- `models.<id>`: `owner` (team ID), `subscriptions` (team ID → `{kind: "assigned" | "following", entities, at, channel?}`, shown as Acts on and Follows; `following` adds `all` (all entities) and `filter`: `all` | `unhealthy` | `commitments`), `lastChange` (`{by, at, what}`: the settings and subscriptions), `ownerChange` (the same shape: take, remove, set), and today's settings. Notifications default to off for a model without an
  entry.
- `teams.<id>`: channel, Workflow link, contact point, default model, `lastChange`. A model's channel for a team is
  on the subscription (`models.<id>.subscriptions.<team>.channel`), not on the team entry; it needs the Teams bot.

Each fact lives in one place: the model holds who's subscribed and how; the team holds how to reach it.

Later, a custom model can declare `owner:` in its YAML (a team by name); a declared owner is read-only in the UI, like
provisioned settings, so a model kept as code stays as declared. That needs an optional interface in
`pkg/engine/healthmodels` so `ownership` reads it without knowing the source.

## Packages

Ownership is its own domain, source-neutral like the rest: model and entity IDs are opaque strings, so Azure Monitor
health models and custom models work the same, and no Azure or custom-model code is involved.

| Package | Owns | Must not import |
| --- | --- | --- |
| `pkg/engine/ownership` (new) | The owner and subscriptions with their kinds; the rules (take, release, set, subscribe); who gets a card (`Route`) and who a copy (`Copies`: a model and an entity → the teams that follow and can receive, with each destination and filter; the filter's admission is the notifier's, because it needs the state and the model's graph) | `pkg/engine/notify`, `pkg/engine/sources/*`, Grafana's API |
| `pkg/platform/access` (moved out of `pkg/app`) | Who may do what: Grafana's org roles, teams and team admins, read with the app's service account; answers the questions `ownership` and the resources ask | `pkg/engine/notify` |
| `pkg/engine/notify` | Unchanged role; `routes.go` asks `ownership.Route` and posts a card or a copy to each team; the subscription filter decides whether a copy starts | `pkg/engine/sources/*` |
| `pkg/engine/notify/card` | The copy: the card without Acknowledge and Resolve, headed "Following · read-only", in `cardState` and the thread lines like every card | — |
| `pkg/features/install` | One enriched alert rule per team with a contact point (`azxmod-healthmodels-enriched-<team ID>`: its cards and copies as the rule's query `openCards` with `team`, the contact point as its receiver), in place of the plugin-wide enriched rule, which it deletes | — |
| `pkg/app` | Wires them; the resources (`GET`/`PUT model?id=` gains the owner and subscriptions; `PUT teams/{id}` loses what it owns) | — |

## Not built yet

- "Set by <team>" on subscriptions (they keep the time, not who; the model's `lastChange` has the login).
- "+N following" on the home page.
- A thread line when the Acting teams of a card change (the copy is redrawn, not announced).

## Build stages

Each stage is usable on its own, one after another:

1. **Owner and Assigned subscriptions**: the `ownership` and `access` packages; take, release, set; Assigned subscriptions in the
   model's settings; the routing with the no-channel rule; notifications on for every model; the model settings, owner and home pages (**No owner**).
2. **Subscriptions in Teams** (built): follow in the team settings and in the model's settings, the copy in the team's channel,
   the filter, the per-model channel override (`pkg/features/teamsettings/follow.go`, `ownership.Copies`, `notify/follow.go`, the copy in
   `pkg/engine/notify/card`).
3. **Contact points** (built): each team's contact point (`teams.<id>.contactPoint`, a Select in the team settings over the
   contact points the app reads with its service account, `GET contact-points`), one enriched rule per team for its
   cards and copies, in place of the plugin-wide enriched alerts. The contact point is a target of kind `enriched`
   beside the channel (`teamSettings.targets`), so `can receive`, `Route`, `Copies` and `Team.Targets` need no case of
   their own; a subscription's channel replaces only the Teams channel.

## Who changed what

Every change of the operations records `lastChange` (`by` the Grafana login, `at`, `what`) on the model or team entry
it touched, overwritten each time, and logs one Info line (`user`, `model` or `team`, `what`): "notifications off",
"subscriptions", "channel". The owner's actions write `ownerChange` instead, on the same entry and in the same shape
("owner set to Platform team", "taken for Platform team", "owner removed"): the Owner box shows it, the other boxes show
`lastChange`, and neither writes the other's. The resource handlers in `pkg/app` carry the text (`audit.go`); a save
that changes nothing leaves it as it was. A catalog records it too, on its entry in `operations.catalogs`. Setting the owner that already owns the model changes nothing and stamps nothing. The pages show it
under each box.
