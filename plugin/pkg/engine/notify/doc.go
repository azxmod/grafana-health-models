// Package notify is the delivery core of the alert cards (docs/notifications/): it turns Grafana's alert notifications into
// cards, posts them through the channels, updates them in place, replies in their threads, watches the open ones, and
// holds back what a mute or a maintenance window covers. Muting is features/mute, the maintenance windows are
// features/maintenance; both plug into the core through Hooks (pkg/app wires them).
//
// Start here: notify.go (Notifier, New, Hooks and WindowScope, HandleNotify: Grafana's webhook contact point calls
// POST /notify), post.go (send, postOrUpdate: post, update and reply in each channel), reopen.go (the read error that fires within 30 minutes of its card resolving takes that card back; flaps: an entity's alert that fires again within the cooldown, reopenWithin, default 10 minutes, continues the same card, incident and thread), flap.go (the end of a card's flapping, told once by the watcher: flapEnds, endFlap), images.go (the Renderer of notify/images at work: reusing a card's images, attachesImages), delivery.go (a card waits for its images: drawn in the background, 503
// while not ready, the next flush posts it), watch.go (the watcher: the hooks' steps, then
// each open card's failing path against its timeline: the changes are one reply in its thread, a changed path redraws
// the card at most every few minutes), holds.go (what holds a notification back, its mute or a
// window, and Redraw and ReleaseHeld that follow), held.go (what of a held notification still fires: Grafana's
// Alertmanager), deliveries.go (noteDelivery: the last result per
// team and channel kind, in words: shown in the team's settings), status.go (resource GET /notifications), resources.go (Clip; the role checks are the plugin's, pkg/platform/access), sanitize.go (WithExternalURL: the address the cards link to), routes.go
// (who gets a card: the teams pkg/engine/ownership routes to, each with its destinations), enriched.go
// (the channel without a chat: a team's contact point is its target, and the open cards under the team are what its
// enriched alerts' rule reads, resource GET /open-cards?team=), unreached.go (the team's destinations that don't
// reach Teams, as alerts of the same rule: the team hears it through its contact point), channelcheck.go (the
// watcher asks each team's channel whether it takes cards, without posting), testcard.go (a team's test card: an open alert marked TEST on its model, with the graph image, no buttons that act on an alert and no record,
// resource POST teams/{id}/test, with ?kind=email a test email), links.go (the Resolve link on each firing bot card, its second step after the post, the watcher's renewal and redraw), mentions.go (who to notify: the tags a team's rules mention on a card's first post and in the replies of its thread, in the channel that can mention; mentionFor, sendReply), closing.go (what the Resolve page changes in the records: close, reconnect, redraw; features/resolve is its page's resource), escalation.go (a resolve held while its entity still fails, so Degraded to Unhealthy is no recovery: holdResolve, closeHeld), ending.go (a card closed for a reason, card.Why, never as recovered: Grafana paused or deleted the rule, Notifications off, an alert the watcher finds gone, a test card's age: endGroup, endCard, checkGone; the pure rules are the package endings: Why, Continues, Grace, Look), events.go (what the notifier tells the alert timeline, pkg/features/timeline, through alertevents.Recorder: emit, eventFor, the hourly prune of old events and unreferenced images), emit.go (the events of what happened: emitPosted, emitChange, emitBack, emitFlapping, emitHeld, emitUnmuted, emitReadAgain, noteDeliveryOf; a read error ("can't read" card, no model) tells its events under card.ReadErrorModel with the card's group as the entity, so its drawer has a timeline), update.go (postOrUpdate's branch for a card that exists: updateInPlace), incidents.go (an incident's start and running number: incidentOf, incidentNumber, numberCard). notifytest is the shared test fixture.
//
// The records are notify/records (cards, intents, mutes, windows, held notifications and deliveries in the state), the
// graphs a card depends on and its nested models are notify/graph, and the images notify/images; the notifier holds
// them and users of them import them directly.
//
// Email is one more channel kind (card.KindEmail, pkg/engine/channels/email): a team's addresses are its target. A team with an
// address makes the images render without a storage account (attachesImages: the channel attaches the PNG from
// memory, card.GraphImage.PNG), and sendTo gives each notice SignResolve for a channel that knows its reference first.
//
// Slack is another kind (card.KindSlack, pkg/engine/channels/slack): a team's channel ID is its target, independent of its Teams
// and email targets. Slack embeds the image (uploads it) unless the Slack images setting is Linked (embedsFor), and a mention
// belongs to a channel kind (card.Mention.Chat; mentionsOf(team, kind, model)). A mention can be limited to models
// (card.Mention.Models, Match): mentionsOf reads the card's model from the lead alert's model_id and model labels, and a
// card without a model (a read error's) mentions only the tags without a scope.
//
// Must not import: features/mute or features/maintenance (they import the core), pkg/engine/channels/teams, or any other channel's
// package. It talks to a channel only through card.Poster and card.Updater; what a card shows is card.Notice and
// card.ThreadLine (pkg/engine/notify/card), which each channel renders.
//
// Invariants:
//   - One card per team's group (card.TeamGroup: the team and the notification group, the model and entity, one
//     commitment) and channel kind; a team's mute and held notification are its own the same way. A channel that
//     updates cards (card.Updater) keeps it until resolved and replies with each phase change; one that can't posts
//     anew each time and the watcher leaves its cards alone. A notification also reaches every open card of its
//     group the routing no longer names (updated, never posted anew), so a resolve closes every team's card;
//     what a mute or a window held back is posted to its team only.
//   - One store for every record (notify/records: cards, intents, mutes, windows, held, deliveries), one lock, written
//     in an order a stop recovers from (its doc.go). The core, the mute and the maintenance packages change the
//     records only through Records' exported methods. Put, Intend, Unintend, Hold, DropHeld, ReleasedHeld and State
//     (the intent and post sequence, what is held) are the core's own; mute, maintenance and resolve use the mutes',
//     windows' and open alerts' methods (records/doc.go lists them).
//   - The plugin may stop at any moment (docs/contributing/design/alerting.md, "Survive a stop"): a new card's intent is written
//     before the post and its reference after (one found on start is a post that may be in the channel twice); a
//     phase is written before its thread line; nothing is posted without holding the state (Records.Intend fails);
//     the watcher works out what's due (mute ends, window starts and ends, releases) from the stored records, and
//     writes a step as applied only after its work, so a stop redoes it once.
//   - A new bot card is posted without its Resolve link (the message ID is known only once posted) and updated with it
//     at once: its record is stored stale first and cleared after the update, so a failed update or a stop in between
//     is redone by the watcher (redrawStale) from the record. A card closed with Resolve is stored resolved, closed
//     and stale before its message is redrawn, the same way. No bot secret, no Resolve and no second step.
//   - An "until it recovers" mute ends with its card, whatever closes it: the resolving notification, Resolve (also
//     without the card's record), or the watcher finding every card of its group resolved or gone with nothing held
//     (Records.OrphanMutes). A gone team's or model's mutes, held notifications and windows are dropped
//     (ForgetTeams, ForgetModel).
//   - The records hold no signed links (records.BlobRef): a card's images are signed where it is drawn
//     (images.Renderer.Restore). A held notification is its group's keys (records.HeldRef); what still fires is read again
//     when it's released (stillFiring).
//   - A team's muted card gets no new card and no thread replies, in any channel; its open card still updates and
//     says so. A notification no open card shows is held back with the mute and, when it ends, what still fires is
//     posted.
//   - A maintenance window holds back what it covers the same way: decided per notification (holdOf asks the
//     WindowScope after the mute), not stored per group. Its notifications wait in the records (held) and are posted
//     when no mute and no window holds them any more, as far as they still fire. The card says "Maintenance <name>: <reason>, until <time>".
//   - Notifications off (an operation, read on each use): nothing is posted; the resolves that pausing the rules
//     sends still close the open cards.
//   - A Following copy (follow.go) is a destination of its own: its team part is card.FollowTeam(team), so its card
//     record, mute, held notification and thread are its own and never shared with the acting card. The subscription's
//     filter decides only whether a notification starts one (copiesOf: a firing notification, admitted); an open copy is
//     updated by every notification of its group and closed by the resolve, whatever the filter says. It has no Resolve
//     link and is never settled stale. Copies never enter Operations.Route.
//   - The alert timeline's events are written after the work they tell of and never fail it (alertevents.Send: logged); an
//     event that a retry or a restart could write twice, or that each team's card tells alike, has a natural key (the state change
//     and the incident, not the second it was seen), and the store keeps one. They carry the card's incident time
//     (Timeline.Since), not the alert's own fired time, which changes when Azure raises it again with another severity.
//   - n.mu keeps a notification and the watcher from changing the same card at once; what holds a card (the
//     window scope reads the model's graph) is read before it.
package notify
