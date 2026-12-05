// Package mute is Mute (docs/alerts/mute-acknowledge-resolve.md): muting a commitment from its card, the mute resource behind the app's
// Mute page, and the watcher's step that ends the mutes that ran out.
//
// Start here: mute.go (Mutes, New, Set: mute or unmute a group and redraw its cards; Round: the watcher's step),
// resource.go (HandleMute, the resource GET and POST /mute), rules.go (what a request may ask: muteAction, muteLength, newMute, plain functions), alert.go (the POST with scope=alert: the Alerts page's
// drawer mutes or unmutes an alert for every team that got its card).
//
// The mute records, and what a mute holds back, are the core's (records.Records, records.Mute): this package changes
// them only through the records' methods, so a mute that ends hands its held notification on in the same write
// (Records.EndMute), and the core's ReleaseHeld posts it once nothing holds it.
//
// Must not import: features/maintenance, pkg/engine/channels/teams or any other channel's package.
//
// Invariants:
//   - A mute belongs to the team's notification group (card.TeamGroup), in every channel: each team mutes its own
//     card. While it holds: no new card and no thread replies; the open card still updates and says so.
//   - A mute of an alert (scope=alert, notify.OpenAlertOf) is one mute per group of the teams that got its card, the Follow
//     copies' included, made in one request. The user must be a member of a team that got the card (not a copy's), a
//     team admin of one, or an org Admin (the one Permission); Resolve needs an admin; an alert that only copies got
//     is not handled (404). It sets the groups that aren't muted and leaves a mute that stands (SetIf with "none": a
//     team that muted meanwhile gives 409), and an unmute with seen is checked on the first muted group (409). A group
//     that couldn't be saved is named (502; saveError) and is as it was; a card that couldn't be redrawn is a warning.
//   - Ending a mute: the record is marked Ended, its cards are redrawn, then it's forgotten (FinishMute). A stop in
//     between leaves the Ended record, which Round finishes on the next start; a mute set again meanwhile is left
//     alone.
//   - Round works from the stored mutes alone: a mute that ran out while the plugin was stopped is ended on the next
//     round.
//   - Everyone reads a card's mute; Permission decides who mutes (pkg/app: the card's team members and org Admins); the user's
//     login is "Muted by".
package mute
