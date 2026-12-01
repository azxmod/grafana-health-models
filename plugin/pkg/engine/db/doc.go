// Package db is the plugin's own database: the health history of every model, in Azure's shape
// (hm_history: getHistory's transitions, hm_signal_history: the changes of a signal's state, hm_entities: the
// entities as last seen, hm_snapshots: what a source's poll read, as the source gave it, and hm_settled: what a source returned for a time that has settled; docs/contributing/design/database.md), in SQLite (the default, a file), PostgreSQL or MySQL, the engines
// Grafana supports. The state's tables (hm_models, hm_teams, hm_resource_types, hm_tenants, hm_custom_models, hm_maintenance, hm_mutes, hm_cards, hm_intents, hm_deliveries, hm_lease, hm_state_gen) are migrated here and used by pkg/engine/state.
//
// Start here: config.go (Config, the engine and its connection), db.go (Open: the driver, the pool, a ping,
// the migrations), migrate.go (the embedded migrations in migrations/<engine>/NNNN_name.sql and the lock around
// them), dialect.go (what differs per engine: placeholders, insert-or-ignore), transitions.go (RecordTransitions,
// Transitions, LastTransition, LastStates), signals.go (the signal equivalents), prune.go (Prune), entities.go (SeenEntities, Entities,
// LastSeen), alertevents.go (AddAlertEvent, AlertEvents, PruneAlertEvents: hm_alert_events, what happened to an alert, by its model, entity and the time it opened; the timeline; EndIncident sets the end an incident is joined by), incidents.go (IncidentNumber, IncidentNumberOf, IncidentsFiredIn, IncidentByNumber, PruneIncidents: hm_incidents, one running number per incident, by model, entity and the time its card opened), images.go (PutImage, Image, PruneImages: hm_images, the tree images of cards and timeline events by the hash of the PNG), groupsync.go (PutGroupSync, GroupSyncOf, KeepGroupSyncs: hm_group_sync, the last result of each team's sync from its Entra ID group), inbox.go (AddInbox, Inbox, DeleteInbox: hm_notify_inbox, the notifications a replica without the state stores for the holder), snapshots.go (SaveSnapshot, Snapshot, KeepSnapshots: opaque documents by kind and model with their read time), facts.go (Flapping and OldestHistory: what Diagnostics asks of the history), seeded.go (DeleteAlert, DeleteTransitions, DeleteSignalPoints: by-key deletes for the development seed's clear).
//
// Invariants:
//   - Pure-Go drivers only (modernc.org/sqlite, pgx, go-sql-driver/mysql); the backends build with CGO off.
//   - Timestamps are UTC instants stored as microseconds since the Unix epoch (BIGINT on every engine): no time
//     zones and no days in the database; a per-day view is worked out at query time.
//   - Model and entity IDs are opaque strings, compared byte for byte (the MySQL columns use a binary collation).
//     The model's root is an entity like the others. A model's key is its full ID in every table and for every source
//     (custom/online-shop for a custom model, the ARM ID for an Azure one); no table keys a model by a name of its own.
//   - The timeline's tables (hm_alert_events, hm_incidents) key a model by ModelKey (lower case, trimmed: the same as
//     ids.ModelKey) and an entity by its lower-cased name, compared with =; the reads give back the model ID the
//     caller asked with. An incident's end follows its events: an event that is new ends or reopens it in the transaction
//     that stores it (AlertEvent.Incident), an end only moves forward and a reopening clears only an end not later than itself.
//   - A transition is identified by (model, entity, occurred_at), a signal point by (model, entity, signal,
//     occurred_at): recording it again stores nothing new, and the first state recorded for that instant stays.
//     Dropping repeats of the same state is the caller's job.
//   - Reads give the window (from, to] and the last row at or before a time; Prune keeps each entity's and
//     signal's newest row before its cut, so the state a retained window starts in is not lost.
//   - hm_entities.first_seen is where an entity's history is complete from, last_seen when it was last confirmed;
//     SeenEntities only moves the first back and the last forward.
//   - The migrations run once, in order, when Open is called, whatever the number of instances starting at once:
//     each takes the engine's lock first (SQLite: a write transaction, PostgreSQL: an advisory lock, MySQL:
//     GET_LOCK), reads what is applied and applies the rest. A MySQL migration must be safe to run again,
//     because its DDL can't be rolled back: it checks information_schema itself before each CREATE INDEX or
//     ADD COLUMN (MySQL 8 has no IF NOT EXISTS for them; CREATE TABLE IF NOT EXISTS it has). A lock that can't be
//     released takes its connection out of the pool.
//   - SQLite is for a local disk, in WAL mode (journal_mode WAL, synchronous NORMAL) with a pool of up to 4 connections: reads
//     go on while one connection writes, writers take turns (_txlock=immediate, busy_timeout). WAL adds -wal and -shm files
//     beside the database. A data folder on a network share uses PostgreSQL or MySQL.
//   - The tables are prefixed hm_, so the database may be shared with other software.
//   - Times are taken at microsecond precision, as they are stored; IDs, signal names and texts are limited to
//     the MySQL columns' sizes on every engine.
//   - Open fails for a database whose schema is newer than the binary's migrations.
//
// Must not import: any other package of ours, pkg/engine/healthmodels or any source. States are plain strings here.
package db
