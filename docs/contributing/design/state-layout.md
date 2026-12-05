# The state's layout

How the plugin stores what it keeps: the operations (what people decide and change while running it) and its records
(cards, intents, mutes, maintenance windows). The code is `pkg/engine/state` (the storage, over the tables of `pkg/engine/db`), `pkg/platform/operations` (the
operations), `pkg/engine/notify/records` (the records, `persist.go`). The surviving of a stop is in
[alerting.md](alerting.md#survive-a-stop-pkgenginestate).

## The storage interface

State is **documents**: a kind, a key, a revision and JSON. Everything above `pkg/engine/state` works on that and knows
nothing of where the documents live.

| Kind | Key | Holds |
| --- | --- | --- |
| `model` | the model key (lower case) | owner, notifications, alerts source, subscriptions, last change |
| `team` | the Grafana team ID | channel, Workflow link (sealed), contact point, default model, last change |
| `catalog` | the catalog's name | your changes to its resource types, last change ([resource-types.md](resource-types.md)) |
| `custommodel` | the model's name | the model as the YAML file's structure in JSON, canonical, and the last change |
| `tenant` | the tenant key (an Azure tenant ID, a custom model's `tenant:`, or `default`) | the name people gave the tenant, last change |
| `card` | the card key | message reference, last notification, images, phase |
| `mute` | the notification group | the mute, and what it holds back (the held notification) |
| `intent` | the card key | a card about to be posted |
| `window` | the window ID | a maintenance window and its applied phase |
| `delivery` | the team ID and channel kind (`7/teams`) | the last result of a team's destination |

The interface (`Store`, over a `Backend`):

- `Get(kind, key)`, `List(kind)`.
- `Put(kind, key, doc, rev)`: a compare-and-swap. It fails with `ErrConflict` when the stored revision isn't `rev`
  (`0`: the document must not exist; `state.Any`: no check, for the records, which only the lock's holder writes).
- `Delete(kind, key, rev)`.
- `Batch(ops...)`: every revision is checked and nothing is written when one differs; one transaction in the database.

Every document has a revision: the number its write took from the kind's generation (below), so a revision is never used twice in a kind. Writes need the lease (`ErrNotHolder`) and a readable state
(`ErrReadOnly`). A store that lost the lease
(another instance took it over) waits for it again and takes it back once the other's lease has expired or is gone;
it reads the documents again then.

## The database backend

The documents are rows in the plugin's own database ([database.md](database.md)); the plugin has no other
storage. Each kind has a table of its own, the same on SQLite, PostgreSQL and MySQL (migrations `0004_state_tables`, `0013_tenants`, `0017_state_revisions`, `0020_custom_models`).
Every table has the key, `rev`, `changed_at` and `data` (the JSON), and no other column:

```
hm_models          model_key                                  a model's settings and ownership
hm_teams           team_id                                    a team's settings
hm_resource_types  catalog                                    a catalog's changes
hm_tenants         tenant_key                                 a tenant's name
hm_custom_models   model_name                                 a custom model made through the API (the model as JSON)
hm_maintenance     window_id                                  a maintenance window
hm_mutes           mute_group                                 a mute and what it holds back
hm_cards           card_key                                   a posted card
hm_intents         intent_key                                 a card about to be posted
hm_deliveries      delivery_key                               the last result of a team's destination
hm_lease           name, holder, expires_at                   one row, name "state"
hm_state_gen       kind, gen                                  a counter per kind, raised by every write of the kind
hm_alert_events    model_id, entity_key, opened_at, event_key an alert's events (not a document: database.md)
hm_images          id (the hash of the PNG)                   tree images (not a document: database.md)
hm_incidents       number (model_id, entity_key, opened_at)   an incident's running number (not a document: database.md)
```

- `data` is the document's JSON, `changed_at` microseconds since the Unix epoch. A key is up to 600 characters; MySQL
  compares keys byte for byte (`utf8mb4_bin`), like the other engines. The kind names the table
  (`pkg/engine/state/tables.go`); a kind without a table is refused.
- **Retention.** The store deletes nothing by itself: `Records` (`pkg/engine/notify`) forgets the cards closed, mutes
  ended and deliveries made before the records' retention and the windows ended before the history's, and its flush
  deletes their documents ([database.md](database.md#retention)).
- A key is stored as it is: a model's key keeps its case and its `/`. The old file names and their encoding are gone.
- **A write is one transaction.** For each operation it reads the stored revision (locking the row on PostgreSQL and
  MySQL), compares it with the one named (`0`: the row must not be there; `state.Any`: no check), then `INSERT`s a new
  row, `UPDATE`s with `WHERE rev = <read>` or `DELETE`s. A different revision is a `*ConflictError` and the
  transaction rolls back, so a `Batch` is all or nothing in the database, not only in memory. Memory is changed after the
  commit.
- **The fence is in the same transaction.** The write first reads the `hm_lease` row with `holder` equal to the
  instance's ID, locking it until the commit. A takeover (an `UPDATE` of that row) waits for the write, and a write after
  a takeover finds another holder: `ErrNotHolder`, nothing written.
- **Reads** are from memory, which Load fills from the tables when an instance takes the lease.
- **Generations.** `hm_state_gen` has a row per kind. A write raises the row of each kind it wrote by the number of documents it wrote of the kind, in
  the write's own transaction (a refused write raises none), and those documents take the numbers up to the new one as
  their revisions. An instance that doesn't hold the lease (`Store.Refresh`, at
  most once a second) reads the counters, one small query, and reads again only the tables of the kinds whose counter
  differs from the one its memory holds; `Get` of such an instance reads the one document. `Store.Version(kind)` counts
  the times a kind changed in memory (loaded, refreshed, or written by this instance): the operations and the records
  keep the version they decoded and decode a kind again only when it moved, so a replica's read route costs one counter
  query when nothing changed. The store's mutex is not held while the database is read. A counter is read before the
  tables, so a write that commits between is read twice, never missed. A kind with no counter in memory counts as moved, and until
  a first read has worked an instance reads everything. An older build that holds the lock writes without raising the
  counters, so a replica of this version does not see its writes (pre-release: there is no compatibility; update every
  instance).
- **Held notifications** are inside their mute's document (`hold`). A group held by a maintenance window alone has a
  `mute` document with `holdOnly`. Ending a mute, which hands its held notification on, is one write.
- **Without a database** (its settings are refused or missing, it can't be opened, it is still opening, or it fails
  later) the store reads nothing new and writes nothing, with the reason (`ErrReadOnly`; the state status shows it as
  `noDatabase`): resources that save answer 503 "No database: <reason>", the notifier posts nothing, the pages show one
  banner and Diagnostics a Critical Plugin line. There is no memory mode; a database that fails later keeps the last good
  state. The lock's next take reads the table.
- **Start-up read**: the whole table is read when an instance takes the lease; the log line "Read the plugin's state"
  says how long it took and how many documents of each kind it found.

### The lease

One row, taken and kept with compare-and-swap `UPDATE`s: an instance inserts it when there is none, or takes it over
when the holder's `expires_at` has passed and the row has stayed the same for a whole lease time on the instance's own
clock (a holder on a host whose clock is ahead writes expiries that are already past here, but renews them). The
holder renews it every 10 seconds for 30; `Release` deletes it if it is still the instance's own. Hosts are expected
to keep their clocks within a few seconds.

## Writes that touch more than one document

A stop between two writes must leave a state the plugin recovers from.

| Action | Documents | Order and recovery |
| --- | --- | --- |
| Post a card | `intent`, then `card` | The intent first. A stop between them is an interrupted post: the next holder logs it and drops the intent |
| Update, redraw, resolve a card | `card` (and its `intent` when it posts) | The card first, the intent's removal last. A stop between leaves an intent whose card is recorded, which the next holder settles as posted |
| End a mute | `mute` | One document |
| Release a held notification, a window ending | `mute`, `card`, `window` | Each step is applied after its work and recorded; a stop redoes the step |
| Remove a team | the models that name it, then the team | Models first, the team's document last. A stop between leaves a team nobody names, which the next pruning removes. The start-up read drops subscriptions that name a team with no document |
| Add a team and subscribe it | the team, then the model | The team first |
| Remove a gone model | the model, then its mutes and windows | A stop between leaves records nothing uses; the watcher and the pruning of old records clear them |

The operations are one `Batch` per change in this order: teams written, catalogs, tenants, models, removed teams last.

## Edits at the same time

Several people edit at once: two team admins on one model's subscriptions, an Admin on the model while its owner
switches notifications, two tabs of one person. No edit silently undoes another.

1. **Reads return `rev`.** The model, team, catalog and tenant replies carry the revision of their document; the team drawer's
   subscription rows carry their model's.
2. **Saves name what they change.** A model save sets settings by field, or one team's subscription row; a team save
   sets the settings its box changes (absent means unchanged); a catalog save names its rows; a tenant save names one tenant's name. The server applies the
   change to the document as it is now, under the instance's lock, so changes to different parts both land.
3. **A stale save is refused only when it replaces something that changed.** A save sends the `rev` it read and, for
   what it replaces, the old value (`expect`; for a catalog the changes it read, `base`). When the stored revision is
   the same, the save applies. When it differs, the save still applies if what it replaces is what the page read (or
   already what it sets); if not, it is refused with **409**. A save without `rev` (a script) is not checked.
4. **A conflict says who.** The 409 carries `conflict`: the document's `rev`, its `lastChange` (who, when, what) and
   `current`, the reply the page would get from its GET. The page shows `current`, keeps what the person typed
   where it doesn't collide (the settings switches, an open subscription editor) and shows "Not saved: the model was
   changed by alice 2 minutes ago (subscriptions) since you opened it".
   **A managed setting is refused with 423.** A team or model document lists the settings the settings file sets
   (`managed`, and for a model `managedRows`, the teams whose subscription it sets). A save, from a page or the API, that
   changes a listed setting answers 423 (`reply.Managed`) from the apply function, after the stale check; the file
   applies as the actor `settings file` and rewrites the lists at each apply ([settings-file.md](settings-file.md)).
5. **Catalog rows merge by type.** A save of the rows the page changed lands on top of rows others changed; a row
   both changed differently is a conflict. An upload and a reset replace all the changes, so a newer revision refuses
   them.
6. **The Mute page** sends the mute it showed (`seen`) and is refused when another stands now. The Maintenance page
   only creates windows and ends or deletes them by ID, which never replace another person's row.
7. **Batches are all or nothing** as far as revisions go (`Batch`).
8. **Replicas.** One instance writes (the lease holder). Others read: they follow the generations (above) and decode
   only the kinds that changed, so more than one replica is cheap to read from. Within the instance the operations' lock
   makes each read-modify-write one step. A save across a handover meets a newer document and is refused; the old holder
   can't write.

A revision is never reused, so a page that read a document, which was then deleted and made again, is refused when it
saves: the new document has a higher revision.

## Adding a kind

A new kind of document is one entry and its migration; nothing else in `pkg/engine/state` changes.

1. **The registry:** an entry in `kinds.All` (`pkg/engine/state/kinds`): the kind's name, its table and its key column.
   The start-up log, the backend's reads and writes and the tests' helpers
   (`statetest`) read the kinds from there. Add a `Kind…` constant in `state/docset.go`.
2. **The migration**, in each engine's folder of `pkg/engine/db/migrations` (the next number, the same on SQLite,
   PostgreSQL and MySQL): the table (key `VARCHAR(600)` with the `utf8mb4_bin` collation on MySQL, `rev`, `changed_at`,
   `data`) and a row for the kind in `hm_state_gen` (`INSERT … (kind, 0)`, ignoring a row that exists).
   `TestEveryKindHasItsTableAndItsGeneration` fails when either is missing.
3. **The owner's recipe.** Operations: the type, its field in `Ops`, and one line in `opsKinds`
   (`pkg/platform/operations/recipe.go`); the list's order is the rank order (a change's documents are listed in it, removed
   ones in the reverse; the Batch is one transaction, so the order matters only to what reads the tables one by one), and reading, cloning for a change and the writes of a change iterate it. Records: the kind in
   `recordKinds` and its map in `persist.go` (`loadKinds`, `decode`, `document`, `keys`, and a `touch` where a record changes: a save writes only the touched ones).

## Carrying the operations to another Grafana

`scripts/dev/state-copy.sh` reads `GET operations` from a Grafana (or a file with that answer) and replays it through
the save resources of another: the teams' settings, the models' owners, settings and subscriptions, the catalog
changes. Teams are matched by name. Workflow links are sealed with the state encryption key of the Grafana that holds
them and the plugin never returns them, so they are listed, not carried. Records are not carried.
