// Package resolve is Resolve (docs/notifications/ms-teams.md): closing a bot card left open, or taking it back, from the app's
// Resolve page (/a/<app>/resolve?c=<token>, or with a pasted Teams message link, src/pages/Resolve) on the resolve
// resource.
//
// Start here: resource.go (Resolver, HandleResolve: GET what the page shows, POST the action; the outcomes),
// rules.go (what a request may ask and the refusals: unrecorded, denied, possible, resolveOnly), view.go (what the page shows and the outcome words), handle.go (HandleAlert, the Alerts page's drawer: the alerts with an
// open card, one alert's facts and rights, and Resolve from the app, with a reason), fired.go (what still fires: FiredReader, DatasourceFired, and the rules per group).
//
// The token, the records and the redraw are the core's (notify/closing.go: CardInfo, Close, Reconnect, Draw, Lock,
// RefOfLink): this package decides what the page offers and who may act.
//
// Must not import: features/mute, features/maintenance, pkg/engine/channels/teams or any other channel's package.
//
// Invariants:
//   - A token's signature is checked first; one nobody signed, or signed with another bot secret, is refused with the
//     reason. A pasted link has no signature: it is the user's input, so the checks are the gate. Both: the channel must
//     be one of the owners' (card.Locator), then the user: the record's team's members and org Admins, or, for a message
//     with no record, org Admins and the admins of the team whose channel it is.
//   - What fires is read from the datasource's firedAlerts, never from Grafana's Alertmanager, which is empty until the
//     rule's next evaluation after a start. A read that fails, or a source not ready, means "can't tell" and nothing is
//     offered. A model counts as gone only when the complete model list (not meta.custom.partial) lacks it.
//   - A card whose alert still fires is never closed, with one exception: a pasted link to a message with no record
//     closes without a firing check (nothing says what alert it was for), for org Admins and the channel's team admins only.
//     Reconnect only when the group has no record at all; a resolved
//     record of the message is closed, a record of another message means it was replaced.
//   - Resolve from the Alerts page's drawer (handle.go) is the app's way: it needs an admin of a team that got the card (not a
//     Following copy's) or an org Admin, whatever fires, and closes the card of every team and channel under the notifier's lock
//     (Notifier.CloseWithReason; the Following copies close with their card), then redraws each card, copies included, with the
//     reason (card.Closed.Reason, escaped as text) and says "Resolved manually by <login>: <reason>" in its thread. The handle
//     resource leaves out an alert that only Following copies got (OpenAlert.Acting): their team settings mute a copy. It reports
//     an alert as muted only when every team that got it is (MutedTeams counts them). The signed link and a pasted link keep the rules above.
//   - A POST reads what fires before the notifier's lock (an HTTP read), then, under it, checks the record is unchanged
//     since (Stamp: 409 if not) and changes it, so a notification can't land between; the redraw (Draw) follows the
//     release, from the record.
package resolve
