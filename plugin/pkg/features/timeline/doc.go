// Package timeline keeps what happened to each alert and serves it to the Alerts page's drawer (docs/notifications/): one
// row per event, from fired to closed, with its time and who or what did it. The notifier and the mute, resolve and
// maintenance packages write the events where they happen (pkg/engine/notify/alertevents, the Recorder this package
// implements); the drawer's Timeline section reads them.
//
// Start here: store.go (Store: the Recorder on the plugin's database, table hm_alert_events), resource.go (GET timeline), incidents.go (GET timeline/incidents: the incidents the events tell, with their running numbers, for the History view; GET timeline/incident?number=: the incident a number names, for the Alerts page's ?incident=).
//
// Must not import: another feature, pkg/app.
//
// Invariants:
//   - An alert is its model, entity and the time it fired; the timeline of an alert has the events of every team's card
//     of it. A card's Mute key finds the alert (?card=), a past alert of the History view is named by the three.
//   - Events are written when they happen and never fail the work they tell of (alertevents.Send logs and goes on). There
//     is no backfill: a timeline is complete from RecordedFrom, the oldest event stored.
//   - Every incident has a number (table hm_incidents, one per model, entity and opening time, with the time it ended; the same key always gets the
//     same number): the notifier makes it when the webhook reports the firing alert, before anything is skipped
//     (Recorder.IncidentNumber), and POST timeline/numbers (HandleNumbers) makes the numbers of the incidents the
//     datasource lists (Firing, History) that have none (the datasource's service account and Admins only, no state lock,
//     5 s); a card posted later asks for the same key. The key is the model (without case), the entity (without case) and
//     the start in whole seconds; an alert starting within two minutes after a numbered incident's start, or in the
//     same notification as an alert of the entity that ended within two minutes before it, takes that incident's start, and so does one that starts within two minutes after the end the events
//     gave it (Store.Record sets and clears hm_incidents.ended_at; notify startOf, db.IncidentNumber), and one that flaps a resolved card takes the card's (notify incidentOf). GET timeline/incidents also lists the
//     numbered incidents without events (NumberOnly), so a list doesn't ask for their numbers again.
//   - An event with a natural key is stored once; the first stays (hm_alert_events's primary key).
//   - The timeline retention (timelineRetention, default 400d, never shorter than recordsRetention) forgets events: the
//     lock holder's watcher prunes them hourly, with the images no event shows and no card's record names.
package timeline
