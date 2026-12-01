// Package state is the app plugin's state: the operations (what people decide and change while running it: the
// default models, the teams' settings, the models' owners and subscriptions, alerts sources, Notifications,
// the resource type changes) and the plugin's records (posted cards, intents, mutes with what they hold back,
// maintenance windows), kept as documents. Settings stay in the app plugin's jsonData, secrets in secureJsonData or
// the deployment's environment.
//
// A document has a kind (KindModel, KindTeam, KindCatalog, KindTenant, KindCustomModel, KindCard, KindMute, KindIntent, KindWindow, KindDelivery; the registry
// is kinds/: a new kind is one entry there and its migration), a key, a
// revision and JSON. Everything above the Store works on that: Get, List, Put (a compare-and-swap on the revision),
// Delete and Batch (every revision checked, none written when one differs). Nothing above it knows where the
// documents live: a Backend does (the plugin's database).
//
// Start here: store.go (Store: Open and OpenUnlocked, Source, the document API), backend.go (the Backend interface,
// Doc, Op, ErrConflict), kinds/ (the registry: the table of each kind and its key column), dbbackend.go (the documents as rows of those tables, one transaction per write), dblease.go
// (the lock: a row of hm_lease), lock.go (Run takes the lock and keeps it; HandOver), work.go (Begin and Release
// around the work, ReleaseAll at the exit), statetest (the databases the tests use).
//
// Must not import: any other package of ours but pkg/engine/db (the tables' migrations are db's). Its users (pkg/platform/operations,
// pkg/engine/notify/records persist.go) each own their kinds and their types.
//
// The tables (migrations of pkg/engine/db, the same on SQLite, PostgreSQL and MySQL): a table per kind, each with its
// key, rev, data (the JSON) and changed_at, and no other column:
//
//	hm_models  hm_teams  hm_resource_types  hm_tenants  hm_custom_models  hm_maintenance  hm_mutes  hm_cards  hm_intents  hm_deliveries
//	hm_lease (name "state", holder, expires_at)
//	hm_state_gen (kind, gen: a counter per kind, raised in the transaction of every write by the documents it wrote)
//
// The store deletes nothing by retention: pkg/engine/notify's Records forgets the records that are over and deletes
// their documents through Batch.
//
// A mute's document carries what it holds back (the held notification), so ending a mute is one write.
//
// Invariants:
//   - The plugin may stop at any moment (a restart, a deploy, a crash, a settings save: Grafana makes a new app
//     instance and disposes the old one 5 s later), so what the plugin is about to do is written before it does it,
//     and what's due is worked out from the documents, never from timers in memory. A Batch is one transaction in
//     the database, so a stop never leaves half of it; callers still order the documents of a change so that a stop
//     between two Batches is a state they recover from.
//   - One active writer: the instance holding the lease (the row of hm_lease, renewed every renewEvery for leaseTTL,
//     changed only by compare-and-swap on what the instance read) is the only one that writes. Another instance,
//     the overlap after a settings save or a second Grafana on the same database, reads the table and waits; it takes
//     over when the holder releases the lease (Release: on Dispose, on HandOver when a new app instance of the process
//     starts, at the process's exit, each after the work begun has ended; it deletes the row), or once the lease has
//     expired and stood unchanged for a whole leaseTTL on the waiter's own clock (a crash), or at once when it expired
//     more than a leaseTTL ago. A crash so costs about leaseTTL after the holder's last renewal for an instance that
//     was waiting, and at most leaseTTL after its start for one that started later. HandOver releases every store of
//     the process (one process runs one app, whatever database its settings name). Every lock taken reads everything
//     again; a take whose read fails lets the lock go and Run tries again, so nobody holds a state it can't read.
//   - The fence is in the write's transaction: the backend reads the lease row (locked until the commit on PostgreSQL
//     and MySQL) before it writes, so a takeover can't slip in between. A holder that lost the lease stops
//     (ErrNotHolder from then on, Lost says why) and writes nothing until it holds the lease again. Lapsed closes at
//     the loss; Run, called again, waits like at the start and takes the lease back once the other's has expired or is
//     gone (never while it is renewed; never after Release), reads everything again and runs the OnAcquire functions.
//   - Every document has a revision: the number its write took from the kind's generation (hm_state_gen), so a revision
//     is never used twice in a kind, not even by a document deleted and made again. A write names the revision it read; a different stored one is ErrConflict and nothing is written
//     (Any: no check, for the records, which only the holder writes). The check is in SQL, in the write's transaction,
//     so a save from a page that read before a handover, or before another save, never overwrites what it didn't see.
//     Memory is changed after the commit only.
//   - The documents are all in memory once read (Load, when the lease is taken). An instance without the lease reads
//     a document from the table for each Get, and for List looks at the counters of hm_state_gen at most once per
//     reloadEvery (Refresh) and reads again only the tables of the kinds that moved; Version(kind) says how many times a
//     kind changed in memory, so an owner decodes its copy again only then. The store's mutex is not held while the
//     database is read. After a
//     conflict or a failed write (a commit whose answer was lost may have gone through) the holder reads the table
//     again, so its memory is never left behind the database.
//   - A database that is missing, not open yet or fails to read leaves the store without a state to use: writes
//     answer ErrReadOnly and ReadError says why, until a Load works (the lock's take, or the next write). A failed
//     Load keeps what the backend held (the last good state). There is no memory mode.
//   - Keys are up to 600 characters and kinds up to 32, as stored; MySQL compares them byte for byte.
//   - Start-up logs how long the whole read took and how many documents of each kind it found.
//   - The Source's Key names a database among the instances of the process, so HandOver finds the old instance of the
//     same one.
package state
