// Package records is the plugin's records in the state (pkg/engine/state) for the alert cards: the posted cards, the
// intents, the mutes, the maintenance windows, what mutes and windows hold back, and the last delivery result per team
// and channel kind. One store (Records) with one lock keeps them in memory and writes the documents that changed on
// each change. The notify core posts, updates and watches; this package only keeps what it did and decides nothing
// about channels.
//
// Start here: records.go (Records, New, Card and its stored images: Get, Put, Open, the retention and save),
// intents.go (Intend, Unintend, the intents a stopped holder left: settleIntents), persist.go (a
// document per record, written through state.Batch in the order a stop recovers from: flush), mutes.go (Mute, the
// mutes and their checks: MuteOf, SetMuteIf, EndMute, OrphanMutes, MuteTarget), forget.go (what a gone team or model
// leaves: ForgetTeams, ForgetModel), windows.go (Window, its phases and edits: EditWindow, AppliedWindow, RollWindow),
// held.go (HeldRef, the keys of a notification held back, and Hold, AllHeld, ReleasedHeld, DropHeld), deliveries.go
// (Delivery, the last result per team and channel kind), openalerts.go (the open cards grouped by alert, for the
// Alerts page's Handle drawer).
//
// Must not import pkg/engine/notify or its other sub-packages (notify, mute, maintenance and resolve import it; notify
// keeps aliases of Records, Mute, StaleMute, Window, Delivery and OpenAlert), nor any channel's package.
//
// Invariants:
//   - One store for every record (Records: cards, intents, mutes, windows, held), one lock, a document each (persist.go):
//     a change marks the records it touched, and a save marshals and writes only those, and only when they differ from what was last read or written, in chunks of a few hundred documents per transaction. What a mute or a window holds back is stored in the mute's
//     document (a window's hold in a document of its own kind of mute), so a mute that ends hands its held
//     notification on in one write. A change that touches two kinds is written in an order a stop recovers from: a
//     card before its intent is dropped (an intent whose card is recorded is not an interrupted post). The mute and
//     maintenance packages change their records only through Records' exported methods. Mute, maintenance, resolve
//     and the app use: the mutes (MuteOf, SetMute, SetMuteIf, EndMute, EndMuteIf, FinishMute, AllMutes, OrphanMutes,
//     MuteTarget), the open alerts (OpenAlerts, OpenAlertOf), the windows (Window, AllWindows, PutWindow, EditWindow,
//     EndWindow, DeleteWindow, AppliedWindow, RollWindow, SetAnnotation, ClearUnband, ClearPending,
//     OpenGroupsOf, HeldGroups), the deliveries (Deliveries, AllDeliveries, DropDelivery), and
//     ForgetTeams, WindowsForgetting, ForgetModel, SetRetention. The rest are notify's own, the intent and post
//     sequence and what holds a notification: Get, Put, Open, KeyOf, CardsOf, StaleCards, Intend, Unintend,
//     Hold, AllHeld, ReleasedHeld, DropHeld, ResolveMute, DropRecoveryMutes, SetDelivery, Reload and
//     State.
//   - The plugin may stop at any moment (docs/contributing/design/alerting.md, "Survive a stop"): a new card's intent is written
//     before the post and its reference after (one found on start is a post that may be in the channel twice); a
//     phase is written before its thread line; nothing is posted without holding the state (Intend fails);
//     the watcher works out what's due (mute ends, window starts and ends, releases) from the stored records, and
//     writes a step as applied only after its work, so a stop redoes it once.
//   - The records hold no signed links: a card's images are blob names and expiries (BlobRef), signed where a card
//     is drawn (images.Renderer.Restore).
//   - Records are compact: a card keeps its lead alert (CompactPayload), a held notification its group's keys
//     (HeldRef); what still fires is read again when it's released.
//   - Records is the one place that forgets: each save drops the records that are over (closed cards, ended mutes and
//     old deliveries after the records retention, ended windows after the history retention) and the flush deletes
//     their documents. Only the instance holding the state's lock writes; the other reads again (Reload) the kinds of record whose generation moved in the state, and nothing when none did.
package records
