# Alerting: how it works inside

Grafana watches the health models' **fired Azure Monitor alerts** and delivers them to Microsoft Teams as our own
Adaptive Card. Azure decides what alerts (the alert configuration on each entity);
Grafana evaluates, groups and delivers, and the app draws the card (and mutes it, below).

Give the Azure alerts no action group posting to the same Teams channel, or every change arrives twice.

Notes for maintainers. For users: [Notifications](../../notifications/how-it-works.md). The Teams side (the card, the bot and Workflow
senders, threads and the watcher) is in [teams-card.md](teams-card.md); other channels in
[chat-platforms.md](chat-platforms.md).

## Rules (`pkg/features/install`)

- The app creates two rules per datasource of the type, and one per team with a contact point, in its folder "AzX Health Models" (uid `azxmod-healthmodels-folder`) through
  `/apis/rules.alerting.grafana.app/v0alpha1`, as its managed service account (`alert.rules:*`,
  `datasources:read` in `src/plugin.json`).
  - They're locked: the annotation `grafana.com/provenance: api` shows them as Provisioned, with no Edit in the UI;
    the app can still update them.
  - They're paused (`paused` in the spec) while the app's **Notifications** setting is off, and unpaused when it's
    on again.
  - They're rewritten only when the app's version differs (an update, a changed interval, the Notifications
    setting): the app compares the stored rule with its own (Grafana's rules API keeps no custom annotations, so there's no hash like the
    dashboards'; Grafana's added defaults, a left-out `false` and rewritten durations, `10m` as `10m0s`, count as the
    same).
  - On a fresh install they appear on the first page load: the app starts on its first request.
- **An alerts rule per source, one errors rule, per datasource** (`install.Datasource`, `install.Source`, `ids.AlertsRuleUIDOf`/`ErrorsRuleUIDOf`): the loop reads the datasource's `modelSources` each round and writes a "Health model alert: <source name>" rule for each, whose query is `firedAlerts` with `source` (the source's key); the rule has `execErrState: KeepLast`, so a source that fails (Azure without a sign-in) keeps its own alerts as they were and the other sources' rules go on (one rule over every source failed as a whole, and no custom alert could fire). The UID is `azxmod-healthmodels-alerts-<key>` for the provisioned datasource, and for another datasource `azxmod-healthmodels-alerts-` with eight hex digits of a hash of its UID and the key (a datasource UID may be as long as Grafana's 40-character rule UID limit), its title is `Health model alert: <datasource name> / <source name>`; each rule labels its alerts `azxmod_rule` with its own UID (the card's Alert in Grafana link). The errors rule stays one per datasource over every source (no `source`): it exists to fail when any source does, and one rule per source would raise the same `DatasourceError` alert, one card, from several rules. The card's key is the model and entity, never the rule, so a card of the single rule an older version installed is updated by the new rule's alert; the old rule (UID `azxmod-healthmodels-alerts`) is removed after the new ones are written. A datasource's sources that can't be read keep the last ones; with none yet the round fails and no rule is removed. Its rules (the errors rule and the enriched rules aside) and its rules check at its own `checkInterval`. With more than one datasource the queries carry `owned: true`
  (with one it is false, so the rule is what it always was), and `firedAlerts` keeps only the models the route gives its
  datasource (`dsroute`: `GET routes?datasource=<uid>`, asked by the datasource through `appdata.Routes`, cached 10 s; a
  route that can't be read fails the query, so a guess can't raise an alert twice). A shared source (custom models,
  `healthmodels.Shared`) is read only by a datasource that owns one of its models; the Azure source always is, so a
  datasource that owns nothing (its sign-in is wrong) still alerts on its errors. The sync loop lists the datasources
  each round, writes the rule sets, and deletes the alerts and errors rules of a datasource Grafana no longer lists (a list
  it can't read, or an empty one, changes nothing): the intent is Grafana's own list and rules, so a stop in between is
  finished by the next round. The cards of a deleted alerts rule end as "Alert rule removed" (Grafana resolves its alerts
  with `grafana_state_reason` `RuleDeleted`, `card.WhyOfPayload`). A removed errors rule is not told by Grafana: it resolves
  a read error whose rule is gone with `MissingSeries`, as it does one that recovered. So the "can't read" card of a
  datasource that is not in Grafana's list any more is closed as "Alert rule removed" by the app, first (the sync round,
  `Notifier.EndReadErrorsOfGoneDatasources`, before the rules are removed) and again when its resolve arrives
  (`Hooks.DatasourceGone`, `readErrorOfGoneDatasource`). The titles are the alerts' `alertname`: renaming a datasource while alerts are open ends and raises them again.
  A datasource whose settings can't be read keeps the interval its rules last had, so one failing read never takes its
  rules away; the watcher looks at the open cards as often as the slowest rule checks.
  **A model's route moves** (a datasource comes or goes, or its list changes): the old rule's alert resolves
  (`MissingSeries`) while the new owner's rule raises it, in either order. A resolve of an entity that another of the
  app's rules still fires (`Notifier.otherRuleStillFires`, the Alertmanager's `FiringNow`) is dropped, so the card goes on;
  the new rule's alert updates the same card, which is keyed by model and entity, and an alert that arrives just after
  the card recovered continues it like a flap. The route itself waits: a datasource that fails, says its list is partial,
  or lists no model keeps its models for three reads before they move.
  A firing "can't read" alert of a datasource that is gone opens no card.
  The enriched rules stay one per team, on the first datasource (the open cards are the app's, not any datasource's, so a
  rule per datasource would only multiply them).
- **"Health model alert: <source>"** (uid `azxmod-healthmodels-alerts-<source key>`) runs the datasource's `firedAlerts` query
  with the source's key and without a model ID: every alert currently fired by any visible model of that source (for Azure, in one Resource Graph query). The errors rule below runs it without a source.
  - One Grafana alert per Azure alert (value 1, condition > 0). It fires when Azure fires and resolves when Azure
    resolves. Nothing fired is one unlabeled series at 0 (resolves the alerts). A source that can't answer yet (a
    custom model after a start, `healthmodels.ErrNotReady`) makes the whole answer no frames for a grace period (the
    larger of three `checkInterval`s and two minutes, per source, restarted by a read that works): no data, and
    `noDataState: KeepLast` keeps every open alert, the other sources' too, because a partial list would make the
    missing alerts look resolved and fire again after every restart or deploy. A new alert waits at most the grace
    period. After it, the source's not being ready is an error (the errors rule fires), and an error of any source
    fails the read at any time. The state store failing, or the app not having a model the datasource loaded, are
    errors at once.
  - `missingSeriesEvalsToResolve: 1`: an alert resolves on the first evaluation that works and doesn't list it
    (Grafana waits two by default). Errors and no data keep the last state, so only a working read gets there.
  - Labels: `model`, `model_id`, `entity`, `commitment`, `state` (from `sourceCreatedId`), `severity`,
    `description`, `source` (`azure` or `custom`, from the source), `azure_alert_url`, `azure_model_url`, `azure_alert_id`,
    `azure_state` (New/Acknowledged/Closed, so acknowledging in Azure updates the card), `fired` (Azure's start
    time, RFC 3339; Grafana's own start time restarts with Grafana).
  - A label's value is the same for as long as the alert is: a changed value is another alert (the old one resolves,
    a new one fires). So no live readings: a custom model's alert describes the signals in that state by name, not
    their values.
  - Every label value is at most `healthmodels.MaxLabelRunes` (500) characters, because Grafana's state historian
    stores an instance's labels as annotation tags and skips a value over 512 characters (a key over 100) with a
    warning, "annotation tag exceeds the tag storage limit". The free text (`description`, `commitment`, `model`) is
    cut with an ellipsis; the links and IDs fit by themselves (tested with the longest names Azure allows).
  - Left out: models whose Notifications setting is off (on by default, owner or not) (`postedAlerts`). Which entities
    alert is each entity's own alert configuration (`healthmodels.AlertFor`): Azure's, read from Azure for a model on
    Azure alerts or switched to Grafana alerts, the custom model's `alerts:`. An entity without it never alerts, and
    there is no model-wide setting. No alert propagates: each entity alerts on its own state, and a parent fails only
    as far as the roll-up lets a child's state reach it (`impact`).
  - Read errors keep the last state (`execErrState: KeepLast`). With `Error`, firing instances resolved as
    `MissingSeries` a minute later and posted false "Resolved" cards.
- **"AzX Health Models enriched: <team>"** (uid `azxmod-healthmodels-enriched-<team ID>`) exists for each team with a
  contact point (removed with it): the
  datasource's `openCards` query with the team's ID (the team's open cards, resource `GET /open-cards?team=`),
  condition > 0, pending period 0, `noDataState: Ok`, `execErrState: KeepLast`,
  label `azxmod_enriched="true"`, annotations templated from the series' labels, `notification_settings` to the team's
  contact point (grouped by `alertname`, `model`, `commitment`). Design: [chat-platforms.md](chat-platforms.md).
- **"Health models unreadable"** (uid `azxmod-healthmodels-errors`): the same query with a condition that
  never holds and `execErrState: Error`, so read errors alert (DatasourceError, the "can't read Azure" card). It has
  `keepFiringFor` (five minutes, at least three checks, `keepErrorsFiring`): Grafana resolves it only after that long
  without an error, so reads that fail only now and then (some answer from stored data) are one outage and one
  card; the recovery line says how long it lasted ("Grafana reads Azure again after 12 min"). An error back within
  `reopenWithin`'s 30 minutes of a resolve still reopens the card (`notify.ReopenWithin`). Grafana
  labels the alert `datasource_uid`; the card's group is `DatasourceError` for the provisioned datasource and
  `DatasourceError|<uid>` for another (`card.ReadErrorGroup`), so each datasource has its own card, mute and held
  notification, and Resolve asks that datasource whether it reads again (`resolve.DatasourceReadable`). With several
  datasources the rule's `datasource` annotation names the datasource in the card's heading.
- Both run every `checkInterval`, a **datasource** setting (`jsonData`: 10s/30s/1m/5m, default 30s). It's set in
  the datasource's provisioning file, since a provisioned datasource is read-only in the UI. The notification
  group interval is the same. The app reads the datasource's settings every minute and rewrites the rules when it
  changes. Resource Graph shows a new Azure alert after about a minute, so a short interval mostly speeds up
  acknowledgements and resolves.
- Rules can't read app settings, so the datasource reads the app's
  settings itself (`pkg/datasource/appdata/appsettings.go`):
  - `GET /api/plugins/azxmod-healthmodels-app/settings` as the datasource's own managed service account
    (`plugins.app:access` in `src/datasource/plugin.json`), cached a minute; a failed read fails the query.
  - Each reread also wakes the app (`GET` its `dashboards` resource): after a restart the app and its watcher run
    without anyone opening Grafana.
- Alerting needs numeric-multi frames (`FrameTypeNumericMulti`; otherwise "input data must be a wide series") and
  `"alerting": true` in the datasource's `plugin.json`.

## Delivery (the contact point: `pkg/features/install/webhook.go`)

- The rules route (`notification_settings`) to the webhook contact point "AzX Health Models cards". The app makes it
  itself (`install.Webhook`, once per sync round before the rules): a webhook to its own `POST /notify` at Grafana's
  own address (the app's `grafanaUrl` setting, else the root URL), with `authorization_scheme: Bearer` and the app's service account
  token. No password is in a file. Grafana forwards the caller's identity to the plugin, and the resource accepts only
  an org Admin (the test tools) and that service account (`access.NotifyAccount`, enforced by `notifyCaller`); a Viewer
  or an anonymous caller gets 403.
- Why the app's own account and not a dedicated one: the app can ask Grafana for `serviceaccounts:*` actions, but it
  can't give a new account a role higher than its own (None), and the role Viewer is what lets an account call a
  plugin's resources (`plugins.app:access`). The token lives only in the contact point (Grafana encrypts it with its
  `secret_key`). The URL carries a fingerprint of the token (`?k=`): when the token, Grafana's address or the contact
  point's shape differ, the next round writes it again. The account's identity is checked with `GET /api/user`
  (its uid is `service-account:<id>`), since the SDK's user has no identity type. The resource ignores the payload's `externalURL`
  (links are built on Grafana's own app URL) and any `azure_alert_url` or `azure_model_url` label that doesn't start
  with `https://portal.azure.com/`.
- Resources that take a JSON or YAML body answer 415 to any other content type (`pkg/app/csrf.go`), and the form
  resources (Mute, Resolve, Acknowledge) need the `X-Grafana-Org-Id` header that Grafana's frontend adds: a form on
  another site can send neither, and an anonymous or cookie session can't be borrowed that way.
- Grouped by `model_id` and `entity` (model names aren't unique across sources): one card per commitment. The app
  updates a provisioned rule whose grouping differs.
- `stack/grafana/provisioning/alerting/health-model-alerts.yaml` deletes the contact point "Microsoft Teams (card)" (uid
  `teams-card-health-models`), which signed in with the admin login. Grafana refuses to delete a contact point that
  rules route to, and fails to start if a provisioning file tries, so a Grafana whose rules still route to it starts
  first without that entry. A team can't pick either card contact point as its own.
- The same file deletes the old rules, Grafana's own Teams contact point, its templates and notification policy.
  Provisioned objects stay in Grafana's database after their file is removed.
- An "Email" contact point (`contact-points.yaml`, `GRAFANA_ALERT_EMAILS`, locally Mailpit) exists but isn't
  routed; point a rule at it with `notification_settings`.
- Grafana 13 tests contact points with
  `POST /apis/notifications.alerting.grafana.app/v1beta1/namespaces/default/receivers/{name}/test`.

## Alert timeline

`pkg/features/timeline` (the store and the resources), `pkg/engine/notify/alertevents` (the kinds and the recorder the
engine writes to), `pkg/engine/notify/events.go` (the notifier's side), `src/pages/Alerts/AlertTimeline.tsx`.

What happened to an alert is written when it happens, one row per event, in the table `hm_alert_events`
([database.md](database.md)); the records stay what they are, and the timeline doesn't depend on what a record keeps
or forgets. An alert is its model, its entity and the time its card's incident opened (`records.Card.Timeline.Since`):
Azure or Grafana raises the alert again with another severity and fired time when Degraded becomes Unhealthy, and
that is still the same incident, so `Notifier.eventFor` takes the card's time for the events of a card. The resolve
of the Degraded alert can come minutes before the Unhealthy alert is raised: `holdResolve` (`escalation.go`) keeps a
resolve of an open card while its entity still fails in the model (`Timeline.ResolveHeld`, in the record), the next
alert of the card clears it, and the watcher, after `resolveGrace` (5 minutes), closes the card with the resolve it kept when the entity has recovered meanwhile, trying again each round until it works. No alert came and the entity still fails: the entity has no alert for its state (its alert was removed, or it improved to a state it has none for), so the card closes as `endings.NoAlert`, "No alert for its state", never as recovered. A model that can't be read leaves the hold for `unreadableLimit` (an hour past `ResolveHeld`, so it survives a restart), then the card closes as `endings.Gone`. The close checks under the lock that the hold is still the one it read, so an alert that arrived meanwhile keeps the card. A changed severity is a new alert after the old one's resolve, the same wait as an escalation: the card goes on with the new severity. While notifications are off the watcher does not run: a held card closes when they are on again.

| Kind | Written by | Natural key |
| --- | --- | --- |
| `fired`, `posted` | `postOrUpdate`, `postOnly` | `fired`; the kind, the card and the time |
| `state`, `acknowledged`, `recovered`, `updated` | `emitChange` after the card's update; `acknowledged` also by the Acknowledge page (`POST timeline/acknowledged`, the user's login, before Azure's state reaches the card) | the states and the incident; `acknowledged`; the recovery time; the path's signature and the incident |
| `muted`, `unmuted` | `features/mute` through `Notifier.EmitGroup` (a mute set for an alert is one event, not one per team) | the mute's start |
| `held`, `released` | `send` for what a mute or a window holds back (a window's hold is the notifier's own), `postHeld` | the group and the hold's end; the team and the minute |
| `resolved`, `closed` | `closeWith` (Resolve); `endCard` (`ending.go`: a resolve with `grafana_state_reason` Paused or RuleDeleted, Notifications off, the watcher's `checkGone`, a test card's age) with the reason in `detail.why` | `resolved`; the card, closed with `card.Why` |
| `delivery_failed`, `delivered_after_retry` | `noteDeliveryOf` | the error text; the failure it follows |

- **Never blocks a post.** `alertevents.Send` writes with a 3 s limit and only logs a failure; no recorder (nil) records
  nothing. An event is written after the work it tells about, and after the record that work changed was kept (a card that
  couldn't be recorded tells nothing), so a stop between can lose the event, not the work.
- **A Posted row links the message** when the channel gave a link (`Ref.Link`, put on the event's `detail.link`;
  [chat-platforms.md](chat-platforms.md)): the row's icon opens it in a new tab; a Workflow link or an email has none.
- **The incident is the card's.** A card keeps the time its incident opened (`Timeline.Since`). A card posted while the
  entity's other cards are open (a team first told at the re-fire with another severity) joins their incident
  (`incidentOf`), and its Timeline link names the incident (`&fired=`, `Notice.Incident`), so an old card opens its own
  timeline and not the newest of its group.
- **Once.** The table's key includes a hash of the natural key, so a notification Grafana sends again, or a step a
  restart redoes, adds no second row.
- **Incident numbers.** An incident has one running number across all models (`hm_incidents`, database.md). The notifier
  asks `Recorder.IncidentNumber` for the incident's key (model, entity, the card's `Timeline.Since`) after the post's
  intent is kept and before the post, and keeps the answer in the card's `Timeline.Number`; the same key answers the
  same number, so a post made again after a stop, another team's card of the incident and a Workflow-only team's next
  alert (its record keeps `Since` and `Number` too, so `incidentOf` joins the incident) have the one number. A card
  from before the numbers, or one that reopened, is numbered before its next draw (`numberCard`). The number goes
  into the card's state (`cardState.number`, `Notice.IncidentNumber`) and the recovery line of the thread, so every
  channel says it; the datasource sends it with the alerts (the `Incident` column) from `GET timeline/incidents`.
- **Images.** The renderer sets `TreeImage.MomentPNG` on every drawing (the first theme's). `images.Store` puts it
  into `hm_images` by its hash and the card's record keeps the id (`records.Images.Moment`); a reused drawing keeps
  the id it had; one notification puts each image once however many teams and channels it goes to. The `fired`, `state` and `recovered` events carry the id of the card's image at that moment, so a
  card and its timeline share one copy. The card's embedded copies (`DarkPic`, `LightPic`) are in the same table.
- **Retention.** The watcher round of the instance holding the lock prunes once an hour (`pruneEvents`): the events
  older than `timelineRetention`, then the images no event shows and no card's record names (`Records.ImageIDs`),
  after a grace of an hour.
- **Reading.** `GET timeline?card=<Mute key>[&fired=<incident>]` finds the alert through the card (open, or closed and still in the
  records; `fired` picks its incident, else the newest of its group); `?model=&entity=&fired=` is a past alert of the History view, read as the incident that covers that time
  (`AlertIncidentAt`). The answer has the events with team names (the live Grafana name, else the one kept with the
  event; Viewers don't get a failed delivery's error text), the alert's facts for a closed card, and when the oldest event was recorded. `GET timeline/image?id=` serves
  a PNG; the same readers as the Alerts page. There is no backfill: an alert from before the table has no events.
- **The card's link.** `Timeline` is a button of its own on every card, open or closed (`links.go`: after Health model;
  on a resolved card inside Details with the others), `/alerts?handle=<Mute key>&section=timeline`; the drawer scrolls
  to the box and, with no open card, reads the alert from the events.

## Mute (`pkg/features/mute`, `pkg/engine/notify/records/mutes.go`, `src/pages/Mute`)

Mute and the maintenance windows are packages of their own on the notifier's core (`pkg/engine/notify`). The core keeps
every record (one store, one lock, one write: a mute that ends hands its held notification to `held` in the same
write), decides what holds a notification back (`holdOf`) and redraws and releases (`Redraw`, `ReleaseHeld`).
`features/mute` and `features/maintenance` own their resources and their watcher steps; pkg/app plugs them in with
`notify.Hooks`: the steps run at the start of each watcher round (mutes first, then windows), and the windows answer
`holdOf` through `notify.WindowScope`.

The card's Mute button replaces a link to a Grafana silence: a silence needs the alert's labels (the model's ID can't
go into a Teams link with the other matchers), leaves the card stale (a silenced alert sends no resolved notification)
and doesn't stop the watcher's replies, which the app posts itself.

- The card links to the app's page `/a/azxmod-healthmodels-app/mute?card=<key>`, which forwards the card of an
  alert that is open to the Alerts page's Handle drawer (`alerts?handle=<key>&option=mute`) and mutes a recovered card
  itself: the key is a hash of the team's
  notification group (`MuteKey(TeamGroup)`), the same in every channel; no model ID in the link. The page shows
  the commitment and the model and asks how long (1 h, 4 h, 24 h, until it recovers; not the last once the card has
  recovered) and why (optional, 200 characters), or shows the mute with Unmute.
- It reads and acts through the `mute` resource, JSON (`muteState`): `GET …/resources/mute?card=<key>` the
  commitment, model, current mute (without what it holds back) and `recovered`; `POST` a form `card`,
  `action=mute|unmute`, `for`, `reason`, answering the same plus `message` (what happened) and `warning` (the card
  not redrawn, notifications off), with `team` and `canMute`. Errors are `{"message"}` with 403/404/400. Everyone
  reads; the card's team members and org Admins mute (the
  requesting user's organization role); the read error card can't be muted. Cross-site POSTs are refused by
  Grafana's CSRF check for cookie sessions (the Origin must be Grafana's own); anonymous access (the local Grafana)
  has no session and no such check. The Configuration page's Unmute posts to it too.
- A page of Grafana's frontend rather than the resource itself, because Grafana serves resource responses sandboxed
  (`Content-Security-Policy: sandbox`: no form submits, no scripts) and only the frontend rotates sessions. A browser
  GET on the resource (`Accept: text/html`; cards posted before the page link there) is redirected (302, relative
  `../../../../a/…`, so a sub-path works) to the page.
- A mute (`until`, zero for "until it recovers"; `by`, the user's login; `reason`; the names) belongs to the team's
  notification group, so to that team's card of the commitment in every channel. It's kept in the state next to the cards
  (section `mutes`, see "Survive a stop").
- While it holds (checked when deciding to post, under the notifier's lock so the page can't change it between the
  check and the post):
  - `send` posts no new card in any channel (`postOrUpdate` for channels that update, the Workflow link too); the
    notification is held back with the mute (`held`, its group's keys only), and nothing is rendered for it
    (`drawn`);
  - an open card is still updated in place, without the thread line (`phaseLine`);
  - the watcher still redraws an open card on a dependency change, without the reply.
- "Until it recovers" ends with the notification that resolves the card, which then draws without it, or when the card
  is closed any other way (see "Records end with what they belong to"). A timed mute
  can outlast the resolve: the resolved card keeps the line and Unmute, and the next incident posts no card while
  it holds. When the mute ends (Unmute, or the watcher finding it ran out), what of the held group still fires now
  (Grafana's Alertmanager, `stillFiring`) is posted, its graph rendered then: Grafana would repeat it only after a day.
- Muting and unmuting redraw the group's cards at once from the store: the last notification and its images
  (`Images`: the blob names of the graph's and nested graphs' images, signed again for the draw), so nothing is rendered again. A card stored before the images
  were kept isn't redrawn (it would lose its graph): it shows the mute on its next update. The watcher (with any
  channel) ends timed mutes that ran out every check and redraws their cards; ending one compares it with the stored
  mute first, so a mute set again meanwhile stays. Ending a mute (`endMute`) marks it `ended` and moves what it held
  to the store's `held` in one write; the redraw follows, then the mute is forgotten (`FinishMute`). A stop in
  between leaves an ended mute, which the watcher finishes on its next round.
- With the Workflow link (no updates), the posted card is still remembered per group (`postOnly`) so its Mute link
  finds the commitment.
- The Configuration page reads `GET …/resources/notifications` (Editors and Admins: it shows who muted what; whether notifications and rendering are on, the
  channels, the image storage and service account, the active mutes) and unmutes with the POST.

## Maintenance windows (`pkg/features/maintenance`, `pkg/engine/notify/records/windows.go`, `pkg/engine/healthmodels/maintenance`, `src/pages/Maintenance`)

Planned work on one or more models, each the Model (all its entities) or chosen entities: one-off windows with a name, a start, an end and a reason, owned by the
app like Mute. Recurring windows and leaving a window out of the health objective are not built.
A model's Notifications setting stays the permanent switch for a model in development or deactivated.

- **Targets** (`maintenance.Window.Targets`, `Covers`): a window is `{name, start, end, reason, targets}` and a target is one
  model (its ID, ignoring case; once per window) that is the Model (no `entities`) or has `entities`, each covering the entities
  under it in the model's graph (the graph query's edges, followed downwards). A window holds back an alert when the
  alert's model is a Model target, or its entity is a listed entity or below one. There is no single model/entity scope;
  a gone model's targets leave the windows with their annotation tags (`Forgotten`, run before `ForgetModel` writes the records).
  Nested entities are not followed: their IDs differ, so a window on the nesting entity doesn't reach
  into them. The graph is read only when the answer needs it, and a graph that can't be read covers nothing below (the
  notification is posted).
- **Storage**: the state, next to the cards and the mutes: `windows` by ID (the window, its applied `phase`,
  `deleted`, the Grafana annotation's ID) and `held` by notification group (the keys of what a window held back:
  model, entity, test or demo run, Grafana's address). Not `jsonData`: Editors can't write plugin settings. A window
  is dropped 30 days after its end.
- **Hold back** is Mute's mechanism, decided per notification, not stored per group: `holdOf` (no side effects: the
  group's mute, else the active window covering the lead alert's `model_id` and `entity`) and `activeHold` (on a
  notification arriving) hand the card a `card.Muted` with `Maintenance` set, so:
  - no new card and no thread reply in any channel (`send`, `postOrUpdate`), nothing rendered for it (`drawn`), the
    open card updated in place with "Maintenance <name>: <reason>, until <end>" (`holdText`, the calendar icon; no
    Unmute link, a window isn't a mute; `card.Muted.Name` is the window's name), the watcher redrawing without replies;
  - the enriched alerts follow the cards: `HandleOpenCards` leaves out a group in maintenance.
- **Above a window** (`explainedBy`): an alert whose entity no window covers is held too when the entity has no failing
  signals of its own (the graph's `issueState`) and every Degraded or Unhealthy entity below it is covered by an active
  window or has no failing signals of its own and fails only because of covered ones. The hold lasts until the first
  of the windows behind it ends, and the card names the covered entities (`Muted.Via`: "Maintenance (Storage): …, until …", at most three). The watcher's `ReleaseHeld` re-decides every check, so a second failure outside the windows posts
  the held alert. Window start, end and delete redraw every open card of the model.
- **Locking**: the model's graph is read before `n.mu` (`graphOf`, a 15 s memo, shared by notifications, the watcher,
  open cards and the resource), never under it. Windows change with compare-and-set store methods (`appliedWindow`,
  `endWindow`, `deleteWindow`, `setAnnotation`), so a window deleted or ended meanwhile is not written back.
- **Held** notifications go to the mute's `held` while a mute holds the group, else to the store's `held`, by their
  keys only. A mute that ends hands what it held to the store's `held`; `ReleaseHeld` asks Grafana's Alertmanager what
  of each group that no mute and no window holds any more still fires (`stillFiring`, the app's service account with
  `alert.instances:read`) and posts that, with its graph rendered then (`postHeld`). A group is forgotten only after
  its post; one that resolved meanwhile is forgotten without one.
- **Time passing**: the watcher's step `maintenance.Round` (every check, the first right after the instance takes the state
  file) compares each window's due phase (`due`: "", `active` or `done`, which a deleted window is too) with the one
  applied: when it begins or ends the covered open cards are redrawn (`changed`), and at its end what it held is
  released. The phase is written after the work, so a stop in any phase does it again on the next start. End now and
  Delete only change the window and run `Round` at once; a deleted window is forgotten once applied.
- **Annotation region** (`annotate`): `POST /api/annotations` with `time` and `timeEnd`, the tags one `azx-model:<name>` and `azx-entity:<entity>` per model and entity of the targets, `kind=maintenance` and `azx-window:<id>`, "Maintenance <name>: <reason>" as text (`Window.Label`, also the datasource's band text);
  `timeEnd` is patched when the window ends early and the annotation deleted with the window. The app's service account
  needs `annotations:write` and `annotations:delete` on `annotations:type:organization` (plugin.json). The custom
  models' notes skip `kind=maintenance` (`UserAnnotations`). A failed write is a `warning` in the answer; the window
  works without it.
- **What the datasource shows** (`pkg/datasource/core/maintenance.go`): it reads the windows from the app's resource as its
  service account (10 s cache) and expands each over the entities it covers with the model's own relationships:
  `annotations` rows with `timeEnd` (a region; the graph panel draws a band, a note on a moment stays a diamond), the
  graph's node field `maintenance` (the end in ms, 0 none; the badge on the card and in the drawer) and the
  modelStatus fields `Maintenance windows`, `Maintenance until`, `Maintenance model` (the home page). The datasource
  doesn't read the Grafana annotations back: the store is the source, the annotation is for other dashboards.
- **Resource** `maintenance` (docs/alerts/maintenance.md): `GET` (the datasource's service account too; `model_id` keeps the
  windows with a target on it, `from`, `to`), `POST` JSON (`name`, `targets`, `start`, `end` or `duration`, `reason`; the
  models' names and the entities' titles are looked up through the datasource, 
  an unknown model or entity, no name, no target, a model twice are a 400, each
  with its own message), `PUT …/{id}` (a window that hasn't ended, with `rev`; a running one keeps its start and may not end more than 90 days after it; 409 with the current window when stale),
  `POST …/{id}/end` (active windows only), `DELETE …/{id}`. Permissions: Editors and org Admins; anyone else needs the right for every
  target (`Options.May(model, entity)`: `models.API.MayMaintain`, the owner and Assigned teams of the model). An edit checks the
  targets it changes (taking your model out of a window of several, `Remove from this window`, is one such edit) and,
  when the name, reason or times change too, every old and new target. So a model's owner may put their model into a window of others and take it out again, and nothing more. The user's login is `by`. A window lasts up to 90 days
  and starts now when its start is in the past.
- **Repeating windows** (`maintenance.Repeat`, `pkg/engine/healthmodels/maintenance/repeat.go`; the rule is shaped like Azure Update Manager's
  maintenance schedule and Grafana alerting's time intervals): `interval` and `unit` (day, week, month) counted from
  `startsOn`, `weekdays`, `daysOfMonth`, or `ordinals` with one weekday and `offsetDays`, `at`, `minutes`, `location`, `until`.
  A repeating window is one document: its `Start` and `End` are its current occurrence (the running one, else the next),
  worked out by `Repeat.Next` from the rule in the location's wall clock (`time.Date`, so 02:00 stays 02:00 across a
  daylight saving change). `Repeat.Validate` refuses an occurrence as long as the gap before the next (the shortest gap of the next year's
  occurrences, from the later of now and `startsOn`: a day shortened by summer time counts). The watcher step (`Round`) applies an occurrence's end as for any window, then `roll` calls
  `Records.RollWindow`: the series moves to the next occurrence (no phase, no annotation; occurrences already over are
  skipped) and the occurrence that ran becomes a past window of its own (`<id>-<start>`, `Series` the series' ID, the rule
  kept for its icon, its band), unless it never began while the plugin ran (`Began`, set when its start is applied: no record, its band kept in
  `Unband` until removed). The next occurrence's band and the removal of that band are done by `bands`, every round, from the stored
  windows. Everything comes from the stored document, so a stop loses nothing. End now ends the occurrence and the
  next round rolls on; Edit and Delete act on the series; an edit of a running series keeps the running occurrence and
  applies the rule from the next; an edit after an occurrence's end and before the roll rolls first. A window that happens once has `Zone`, the zone its start was entered in.
- **Frontend**: the page `maintenance` (plugin.json, in the navigation) with the lists (one row per window: its name, the models and entities in a
  line, From, To, Left and By; the Team filter keeps the windows covering a model the team owns or acts on) and the form
  (`components/maintenance`, in the drawer's boxes (`components/Section`, the model page's): Details (Name and Reason,
  counters in the label rows, required marks and field errors); Schedule (`RepeatRow`: Once with Starts, "for" and where
  it ends, or Every N days, weeks or months, the weekdays or the month's days or ordinal weekday plus an offset, Starts on
  and Ends; the line in words last, `repeat.ts`; the time zone is the box's action, `ZoneControl`); Targets, one `TargetsModal` (Select targets: every model a top node with its entities as a graph from the graph query (`components/entityTree/read.ts`, as the team settings read it) and the type icons from `entityList`, read when a model is opened; a model ticked is the Model (no entities), ticked entities narrow it (a pick covers what is below it); the picking logic is `components/entityTree/picks.ts`) and the targets as cards (`components/ItemCard`, the Targets look: name, an Entities badge when narrowed, Remove at once, a second line; a click opens the modal at that model); Schedule and Cancel in a sticky footer; `?model=<id>&entity=<name>`
  fills the first target), the graph card's badge (`NodeCard`), the drawer's row and its Schedule maintenance button, the band in `timeline/NoHistoryBand.tsx`, the home page's badge and line.

## Notifications and Image rendering

Both on unless saved off. Notifications is an operation (the state, read on each use; a save wakes the sync
loop, which pauses or resumes the rules at once); Image rendering is a setting (`jsonData` `rendering.enabled`; a saved change
makes a new app instance):

- `notifications: false`: the alert rules are paused; the watcher's rounds do nothing, so no redraws and no thread
  replies; mutes set meanwhile are only recorded (no redraw). The records and the mutes are kept. Pausing a rule resolves
  its firing alerts (Grafana sends them as resolved): `/notify` still applies a resolve to an open card (updated in
  place with its stored images and marked resolved, no thread line, an "until it recovers" mute ended), so cards
  don't stay open; a firing notification is dropped (204).
- `rendering.enabled: false`: `images.Renderer.Image` draws and uploads nothing; cards have no graph and no status line about it.
- The Configuration page says why nothing is posted: Notifications off, no channel, models
  with notifications off, or none with alerts to post; and the image status: off,
  no storage settings, or no service account. The Diagnostics page's Rendering tab lists the images drawn.

## Owners: who gets a card (`pkg/engine/notify/routes.go`, `pkg/engine/ownership`, `pkg/platform/access`)

- The team settings are in the operations (`operations.teams`, by Grafana team ID: `defaultModels` (model IDs, in order), `channel` (a Teams
  channel ID for the bot), `workflow` (the team's own Workflow link, a secret: sealed as `enc:v1:<base64(nonce|ciphertext)>`, AES-256-GCM, with
  the app plugin's `stateEncryptionKey` (`pkg/platform/seal`); a value without the prefix is plain, so no state version
  changed; GET /operations and the teams resources only say `workflowSet`, and `workflowState` `plain` or
  `unreadable`)). They change only through `PUT teams/{id}` (the team's admins and org Admins);
  nothing else changes them. The ownership is in `operations.models[key]`: `owner`, `subscriptions` (team ID
  The Workflow link:
  - With a key, a saved link is sealed, and an instance that takes the state's lock seals any plain link in one
    write of the operations (`operations.Store.sealLinks`).
  - Without a key, a new link is refused (400); links already plain keep working and show `workflowState: plain`.
  - A link the key doesn't open (key changed or missing) is `unreadable`: it is no Workflow target, so routing falls back
    to the team's channel, or the team can't receive; one warning per team in the log, never the link.
  to `{kind, entities}`, the entity IDs as the alerts' `entity` label has them), `notifications`, `lastChange` (who changed it last); it changes only through
  `PUT model?id=` and `POST model/owner?id=`. No tag carries ownership.
- Routing (`Operations.route` asks `ownership.Route`): the model's owner and the teams that act on the entity, each
  with a channel or Workflow link and its own card (one card for a team that is both); nobody when none can receive,
  which the notifier logs and Diagnostics names from the open incidents (`diagnostics/models.go` `gapLines`: an alerting
  entity no team receives, or only followers copy). The "can't read Azure" card (`DatasourceError`, no model)
  goes to every team that owns a model. A model posts unless its notifications are off (`ModelOff`), owner or not.
- A notification's destinations (`destinations`): each routed team in each channel kind it has a target in (a
  Workflow link wins over the channel), the team's contact point (channel kind `enriched`), and the Following copies; two
  cards for one target are one (an acting team's wins over the owner's, a card over a copy, and an owner that follows its own
  model gets no copy); and every open card of the group
  the routing no longer names (update only, until it resolves). A resolve therefore closes every team's card.
- Each team's card, mute and held notification are kept under the team's group, `card.TeamGroup` (`team:<id>|`
  before the notification group): card keys `teams|team:<id>|model_id|entity`; the Mute link's key hashes it, so
  each team's card mutes on its own. Team "" is the group itself; nothing is routed to it.
- What a mute or a window held back is released to its team only (`postHeld` with `sendTo`).
- Permissions (`pkg/platform/access`), fixed on Grafana OSS: everyone reads; a team's members mute its cards; the members
  of the owner and of the Assigned teams acknowledge the Azure alerts of the model (the datasource asks the app,
  `GET access/acknowledge`); Editors and Admins schedule, edit and end maintenance windows, and anyone with the right for every model they cover (the owner and the teams that act on it, `maintenance.Options.May`); a team's admins change its settings and take an unowned model; the owner's
  team admins change the model and release it; org Admins everything. Teams, members and team admin status (members API
  `permission: 4`) are read as the app's managed service account (`teams:read`, `teams.permissions:read`, and
  `org.users:read`, without which Grafana lists no members), kept 30 s, read again when a team or a role is missing.
- The sync loop forgets the settings of a team Grafana no longer has, takes it out of the subscriptions, and
  releases a model it owned (unowned; the notifications switch stays).
- The dashboard's variable support (`datasource/variables.ts`) sends the default models of the teams the viewer looks as (`viewAs.ts`: My teams, the viewer's teams merged, or one team; `/api/user/teams`) to `modelList`, which lists them first.

## Alerts source per model

Who raises a model's alerts (`pkg/datasource/alerts/statealerts.go`, `pkg/engine/healthmodels/states/statealerts.go`):

- **Azure alerts** (the default for Azure Monitor models): `firedAlerts` reads Azure's fired alerts through Resource
  Graph, as above. **Grafana alerts**: the plugin raises them from the model's health states. A custom model
  (`healthmodels.AlertsFromStates`) is always the second; only a source that is an `AlertSource` without
  `AlertsFromStates` has the choice (`healthmodels.HasAlertsChoice`).
- Operations in the state: `alertsSource` (`azure` unless `grafana`) and `alertsSources`, rows
  `{modelId, source}` that override it (the ID compared ignoring case). The datasource reads them
  through the app settings reader (the app's GET /operations as its service account, cached a
  minute, so a change applies within one).
- `firedAlerts` drops Azure's alerts of the models set to Grafana alerts (so nothing is posted twice) and adds
  `states.StateAlerts` for them: one alert per Degraded or Unhealthy entity that has an alert for that state, the same shape as the custom
  source's (`Alert.Source` `grafana`, `NoSourceLinks`). Severity is the one the entity sets for the state (Azure's alert configuration, or the custom model's `alerts:`); the description
  names the failing signals, never their readings, so the labels stay stable.
- Each Degraded or Unhealthy entity with an alert has an **episode** (`statealerts.go`): its state, its start and its description,
  kept in memory per model and entity with no time limit.
  - The start is the entity's last change into the state, from `getHistory` over the retention. It is read once per
    episode: when the entry is missing (after a restart) or the entity's state differs from the cached one. Reads
    that ask together share one call (singleflight), as do the main and the enriched rule.
  - The start and the description (the failing signals when it was first seen) stay as they are for the episode, so
    the labels, and with them Grafana's alert, stay the same. A start of zero, because the history lags (its last
    change isn't the current state), has nothing before the retention or can't be read (logged, no error), stays
    zero too: the alert has no `fired` label.
  - An entry goes when its entity is no longer in a state it has an alert for. A new state is a new episode with a new start.
  - Models whose notifications are off and entities with no alert for their state are left out before any history is
    read. The severity is the entity's setting for the state (`states.StateAlert`).
- A model whose entities can't be read fails the whole `firedAlerts` answer, like Azure's read does; a failed
  history doesn't. The not-ready grace (`graceperiod.go`) stays with the sources that return `ErrNotReady`.
- The labels have no `azure_alert_id`, `azure_alert_url` or `azure_state`, so the card has no Acknowledge or Azure
  badge (`cardState.fromGrafana`): its buttons are Health model (with the model in Azure behind it for an Azure
  model; none for a custom one), Alert in Grafana (the main rule) and Mute. The label `source` is who raised the
  alert, `azure` or `grafana` (custom models' alerts are `grafana`); the enriched alerts carry it. Whether the model
  has a page in Azure is the presence of `azure_model_url`.
- The group key is the model and the entity, so switching a model's source keeps the commitment's card and its
  mute; the thread says nothing about Azure's state going away. An open custom alert re-fires once after the update
  that changed its `source` label.
- `modelStatus` carries the source per model (column `Alerts source`)
  and counts the entities that define alerts (`Entities with alerts`; its active alerts, for Grafana alerts, are the
  posted ones, whatever Azure's read says) and has a capability column `Alerts choice` (`HasAlertsChoice`), so the home page's
  Notifications column, the posting status and the Configuration page's table follow it.

## Survive a stop (`pkg/engine/state`)

The plugin may stop at any moment: a Grafana restart, a deploy, a crash, a plugin update, or a settings save (the
SDK makes a new app instance on the next request and disposes the old one 5 s later). It picks up where it left off.
The rules, and how each part follows them:

- **Record the intent before acting.** A new card's intent (`intents`, by card key) is written before the post and
  replaced by its reference after it; a failed post drops it. An intent found when an instance takes the state
  means the plugin stopped in between: logged and dropped, so the group's next notification posts a new card. That narrow window (Teams has
  taken the card, its reference isn't written yet) is the one place a card can be posted twice. A phase change is
  written before its thread line is posted, so a stop in between loses the line instead of posting it twice. A mute's
  end and a window's start and end are written first and applied after (`ended`, `phase`); held notifications stay
  until posted.
- **One active writer.** A lease, the row `state` of the table `hm_lease` in the plugin's database (`dblease.go`),
  decides which instance posts, watches and evaluates the custom models. It names its holder (a random ID per
  instance) and its expiry. The holder renews it every 10 s for 30 s. Every change of the row is a compare-and-swap
  (`UPDATE … WHERE holder = ? AND expires_at = ?` on what the instance read), so two contenders never both win. Another
  instance takes it over only once it has expired and the row has stayed the same for a whole lease time.
  - **Fence**: every write of the state reads the lease row in the write's own transaction, locked until the commit,
    so a takeover can't slip in between. One that doesn't name the instance any more (taken over after a stall,
    removed) stops: no writes, so no posts (a post needs its intent written first),
    no watcher rounds. The watcher, sync loop and evaluator stop, and the instance goes back to waiting as at the
    start (it logs "lost the state", the Configuration and Health models pages say "Waiting for the state"). It
    keeps reading the lock and takes the state back once the other holder's lease has expired or the lock is gone,
    never while the other renews it. Then it reads the table again (the other holder may have changed it), runs the
    start-up repair (`OnAcquire`: the intents the other left), logs "holds the state again" and starts the watcher,
    sync loop and evaluator again (`whileHolding` on `Store.Lapsed`: the old ones have ended first; the evaluator
    forgets its states in memory, `Evaluator.Reset`). A take whose start-up repair finds the lease gone is over and
    waits again. A disposed or handed-over instance (`Release`)
    never takes it back.
  - **Release**: on Dispose, at a clean process exit (SIGTERM, `state.ReleaseAll`), and at once when a new app
    instance of the same process starts (`state.HandOver` in `NewApp`, every store of the process): the old instance takes no new work, lets its
    work in progress (`Store.Begin`) end and deletes the lease row. A settings save hands over in well under a second
    instead of waiting for Dispose 5 s later, and never posts twice. A disposed instance that was still waiting gives
    the lease back if it gets it.
  - **A crash** costs about 30 s after the holder's last renewal for an instance that is waiting. A process that starts later takes the lease at once when it expired more than 30 s ago, else once it has expired and stayed unchanged for a lease time: at most 30 s after its start.
    A waiter takes a lease over only when its written expiry has passed and its contents have not changed for a
    whole lease time on the waiter's own clock, so a holder on a host whose clock is ahead, which renews, is not
    taken from.
    Work that outlasts the release's wait (3 minutes) is logged; a card it posts isn't recorded, and the next holder
    lists its intent as interrupted.
  - The instance that doesn't hold the lease (the overlap, a second Grafana on the same database) reads the table
    for its pages and makes requests that may write wait up to 20 s (`App.writes`, 503 after: Grafana sends a
    notification again on its next flush). Its watcher, sync loop and evaluator start only once it holds the lease.
    Hosts must keep their clocks within a few seconds of each other.
  - **Replicas** (Grafana at more than one instance on one database, [hosting](../../install/replicas.md)): every replica
    reads, one writes. A replica that sees another process's instance renew the lease (`Store.OtherHolds`: the same
    holder's expiry moved on while it waited, and the holder isn't a store of this process, which a handover after a
    settings save is) keeps its writing requests out of the 20 s wait.
    - **A notification** (`POST /notify`) on such a replica is recorded before it is acted on, like every intent:
      `pkg/features/notifyinbox` stores the webhook's body (and Grafana's address, for the card's links) in
      `hm_notify_inbox` and answers 204. Each replica's contact point posts to the plugin of its own replica, and with
      Grafana's alerting HA over Redis the replica at position 0 sends first, so refusing there would delay every card
      until another replica's Alertmanager takes over (`ha_peer_timeout`). The holder's `Run` takes the rows oldest
      first every 2 s, runs the same handler (`HandleNotify`) as work its release waits for (`Store.Begin`), and deletes
      a row after the handler answered. A 5xx (images still drawing) keeps the row and the ones after it for the next
      round, up to 10 minutes; a stop between the handler and the delete handles it again, which the card key makes an
      update. A new holder drains what the old one left.
    - **A save** (anything else behind `App.writes`) can't be passed on: the replicas have no addresses of their own
      behind the load balancer, and re-entering through it would need the caller's identity carried by something the
      plugin trusts. The replica answers 503 with `{"code": "not-holder"}` and `Retry-After: 1` at once, and the pages
      send it again (`retryNotHolder` in `src/backend.ts`, 4 tries): the load balancer's next pick may be the holder.
    - The custom models' states are read from the database on every replica ([custom
      models](custom-health-models.md#evaluator)), so a replica's alert rules read the same states as the holder's.
      Grafana's own alerting needs Redis (`unified_alerting.ha_redis_address`) for its replicas to send a notification once.
- **What's due comes from the stored state.** Each watcher round (the first right after the lock is taken) ends the
  mutes that ran out, applies the windows' starts and ends (`maintenance.Round`, the phase written after the work) and
  releases what nothing holds any more (`ReleaseHeld`), from the records alone. Nothing depends on a timer in memory.
- **Compact records.** A card keeps its notification compact (`records.CompactPayload`: the lead alert, without Grafana's
  `__` labels, the `Error` annotation only), about the size of its labels. Held notifications are their group's keys
  (`records.HeldRef`); what still fires is read from Grafana's Alertmanager when they are released, among the alerts of the
  app's own rules that post cards (`__alert_rule_uid__` the alerts or the errors rule: "can't read Azure" is
  `DatasourceError`, which any rule raises). One release at a time per group: a call claims it and posts only if it's still held as it saw.
  A held test card (`plugin/tools/card`) is never posted when its mute or window ends: it's no Grafana alert.

- **Records end with what they belong to.** A resolve ends an "until it recovers" mute, and the same holds when no
  resolve reaches it: Resolve on the card ends it (with or without the card's record, and the card's Following copies'),
  (it also ends the mute of a newer card of that group: Resolve is offered only while nothing fires), and each watcher round ends one whose cards are all resolved or gone with nothing held (`Records.OrphanMutes`: a
  card forgotten after the records retention, a model or team that went). A gone team's mutes and held notifications
  are dropped with the team (`pruneTeams`). A model entry is stamped `missingSince` when a complete model list lacks its model: every source
  answered, and the model's own source listed at least one model and left no definition out (an empty answer is also
  what a lost permission gives; `modelList` with `check` says in `meta.custom.unjudged` which models it cannot judge), unstamped when it is back, and removed 30 days after the stamp (`pruneModels`,
  every 15 minutes, with one Info line "Changed model"): its subscriptions go with it, and its mutes, held
  notifications and windows are dropped. A model that comes back has the defaults, as a new one does.
- **No signatures in the state.** A card keeps its images as blob names with the time their link stops working
  (`blob`, `expires`), never the signed link. A link is signed where one is needed: when a card is drawn or redrawn,
  for the enriched alert's `image_url` and for the stable copy. The Teams message carries a link valid as long as the
  storage account keeps the blob (365 days), because Teams fetches the image when it renders the card. The links are signed for the
  images account and container of the settings now: changing either breaks the images of the cards already posted.
  A card whose images have all expired says "image expired".

The state (`pkg/engine/state`) is documents in the plugin's database: a row per model, per team, per catalog, per card and
so on, in a table per kind (`hm_cards`, `hm_mutes`, `hm_maintenance` and the others, [state-layout.md](state-layout.md)). A state that can't be read (the database isn't open, a failed read) is never
written: the plugin runs on defaults, the Configuration and home pages say so, and saving the operations answers 409
(the page shows why). Every document has a revision and a write names the one it read, so a save from before a
handover or before another save never overwrites what it didn't see; the database checks it in the write's
transaction. The table, the order of writes that touch several documents, and edits at the same time are in
[state-layout.md](state-layout.md).

| Kind | What it holds |
| --- | --- |
| `model` | By model key: `alertsSource`, `owner` (a Grafana team ID), `subscriptions` (team ID to kind, entities, and for `following` `all` and `filter`), `notifications`, `missingSince`, `lastChange`. |
| `team` | By team ID: `channel`, `workflow`, `contactPoint`, `defaultModels`, `lastChange`. |
| `catalog` | By name: the resource type changes, `lastChange`. |
| `card` | The card per channel kind and group: its reference, phase, compact payload, images, dependencies, `closed` and `stale`. |
| `intent` | Cards about to be posted. |
| `mute` | Mutes by group, with the notification each holds back (and the groups a maintenance window alone holds back). |
| `window` | Maintenance windows by ID. |

The database is required: without a usable one nothing is posted (`POST /notify` answers 503, so Grafana sends it again)
and nothing is saved, until it opens. See [state-layout.md](state-layout.md).

The custom models' evaluator keeps nothing the plugin needs across a stop in memory: it reads each entity's and
signal's last state from its store (Grafana annotations) when it starts, and stores every change once. The Azure
models' Grafana alerts' episodes are the datasource's (`statealerts.go`), read again from `getHistory` after a
restart.

## Reliability

- Grafana alone is a single point of failure for the Teams messages. In place:
  - The errors rule alerts on datasource errors.
  - Alerts still fired after an outage are posted late, not lost (the rule reads what's fired now).
  - A dead man's switch in `examples/azure-container-apps` (with `alert_emails`): the datasource logs "Fired Azure alerts read" on every
    successful `firedAlerts` query, and an Azure log alert emails when it's missing for 15 minutes; a second one
    emails on "Notify for alerts failed".
- Planned: an Azure action group that doesn't depend on Grafana and doesn't post to the same channel,
  or a fallback poster (a Logic App that waits, checks Grafana and posts only if Grafana didn't); Grafana HA in
  production. Grafana can't edit messages it didn't post, so there's one poster per channel.
- Open-source Grafana alerting has no acknowledged state (only silences), hence acknowledging the Azure alert and
  the app's own Mute.
- Matching an Azure alert to a state change: an alert's `essentials.sourceCreatedId` is
  `<model>-<key>_<entity>_<new state>_<epoch ms of the change>`, the same moment as the entity's `getHistory`
  transition (a few ms apart).
