# The plugin's own database

The package `plugin/pkg/engine/db` is a database for what the plugin keeps itself and queries by time: the health history of every model. The app opens it when an instance starts ([Settings and lifecycle](#settings-and-lifecycle)). The operations and records, the plugin's state, are in it too, in a table per kind (`hm_models`, `hm_cards` and the others) `hm_lease` and `hm_state_gen`, the counters a replica follows ([state-layout.md](state-layout.md)): the plugin keeps nothing in files.

## What is stored

The history tables are named after Azure's API, so they read the same for Azure Monitor and custom models:

| Table | Azure's API | Columns |
| --- | --- | --- |
| `hm_history` | `getHistory`: an entity's transitions | `model_id`, `entity_id`, `occurred_at`, `previous_state`, `new_state`, `reason` |
| `hm_signal_history` | `getSignalHistory` | `model_id`, `entity_id`, `signal_name`, `occurred_at`, `health_state`, `value`, `additional_context` |
| `hm_entities` | the model's entities | `model_id`, `entity_id`, `display_name`, `health_objective`, `parent`, `first_seen`, `last_seen`, `reconciled_at` |

- Every table keys a model by its full ID, for every source (`custom/online-shop`, the ARM ID of an Azure model).
- **`hm_history`** has one row per change of an entity's state (an index on `occurred_at`, migration 0005, serves the reads by time across models: flapping and the oldest change on Diagnostics): `Healthy`, `Degraded`, `Unhealthy` or `Unknown`. The root is an entity like the others. A stretch the plugin did not evaluate (it was stopped) is a transition to `Unknown` with the reason `not evaluated`, as Azure shows a gap.
- **`hm_signal_history`** has only the points where a signal's state changes, with the value at that moment (null when it has none) and the reason in `additional_context`. The value curves stay with the source: Prometheus for custom models, Azure for 30 days.
- **`hm_entities`** has the entities as last seen: their names, objectives and first parent. `first_seen` is where the entity's history is complete from: for a custom model the first evaluation, for an Azure model the start of the first copy (30 days back). `last_seen` is when the evaluator or the recorder last confirmed the entity: a custom model's last evaluation (every 10 s), an Azure model's last look (every minute). A restart reads it to find what it missed. `reconciled_at` is when the recorder last read the entity's history from the source in full (30 minutes apart, or when its state differs from the record): the next read continues from there, so it survives restarts and settings saves.

- **`hm_alert_events`** (`model_id`, `entity_key`, `opened_at`, `event_key`, `entity_id`, `occurred_at`, `kind`, `actor`, `card_key`, `team`, `image_id`, `detail`) is what happened to each alert, one row per event ([the timeline](alerting.md#alert-timeline)). An alert is its model, entity and the time its card's incident opened (`opened_at`, microseconds, 0 when unknown); `model_id` is the model's key (`ids.ModelKey`, as in `hm_incidents`; the reads give back the ID the caller asked with) and `entity_key` the entity lower-cased (`entity_id` keeps it as the events spell it); the key and the indexes on `(model_id, opened_at)` (the History view's range), `occurred_at` (the retention prune) and `image_id` (the image prune) serve every read; `event_key` is a hash of the event's natural key, so an event written twice (a retry, a restart) is one row. `detail` is JSON (`MEDIUMTEXT` on MySQL), `image_id` the image of the tree at the event. Not a document of the state: the notifier and the mute, resolve and maintenance packages write it through `alertevents.Recorder` and never wait on it.
- **`hm_group_sync`** (`team_id`, `synced_at`, `body`) is the last result of each team's sync from its Entra ID group: when it ran and, as JSON, the group, how many members it added and removed, how many group users had no Grafana user, the logins of the team admins it kept, and its error or warning. The instance that holds the state writes a row after each team's round and drops the rows of teams that no longer name a group; any instance reads it for the team's Members box (`pkg/features/groupsync`, `pkg/features/teammembers`).
- **`hm_notify_inbox`** (`id`, `received_at`, `external_url`, `body`) holds the alert notifications a Grafana replica without the plugin's state received: the webhook's JSON as it came and Grafana's address for the card's links. `id` is the row's own auto-increment, which is the order they are handled in. A replica stores a row before it answers 204; the instance that holds the state handles the rows oldest first and deletes each after its handler answered ([replicas](../../install/replicas.md#notifications-reach-any-replica), `pkg/features/notifyinbox`).
- **`hm_incidents`** (`number`, `model_id`, `model_ref`, `entity_key`, `opened_at`, `ended_at`) is the running number of each incident, one sequence for all models. An incident is its model (`model_id` is `ids.ModelKey` of the ID, compared with `=`; `model_ref` is the ID as first written, for the pages), entity (lower case) and the time its card opened (`opened_at`, microseconds in whole seconds: the card's `Timeline.Since`); `ended_at` is when it recovered, was resolved or was closed (0 while open), set and cleared by the events the timeline stores, so an alert that starts within two minutes of the end (or of the start of an incident with no end) is that incident, in the webhook and in the lists alike (`IncidentNumber` looks for it first; the lookup reaches back 30 days). A card's events set the end in the transaction that stores them, an older opening never clears a later end, and the notifier sets it for an incident no card was posted for when the resolved notification arrives. The migration that made the table carried the numbers over, and the counter goes on above them; the key is unique and `number` is the row's own auto-increment id (`INTEGER PRIMARY KEY AUTOINCREMENT`, `BIGINT GENERATED ALWAYS AS IDENTITY`, `BIGINT AUTO_INCREMENT`). `IncidentNumber` reads the key first and inserts only when it is missing, so asking again (another team's card, a post made again after a restart) gets the same number and burns none; two writers asking at once still get one row, and a lost insert can leave a gap, never a duplicate. The notifier asks before it posts a card, after the post's intent is kept. The prune forgets incidents with the alert events (by `opened_at`); the engines' counters go on, so a forgotten number is never given again. MySQL 8.0 or later: 5.7 resets `AUTO_INCREMENT` to the largest row at a restart, which would give a forgotten number again.
- **`hm_images`** (`id`, `theme`, `width`, `height`, `size`, `created_at`, `png` last) is the tree images as drawn, by the SHA-256 of the PNG. A card's record (`records.Images`: `DarkPic`, `LightPic`, `Moment`) and the timeline's events (`image_id`) refer to an image by its id, so an image drawn once is kept once. The retention prune below forgets the images no event shows and no card's record names, an hour after they were made; storing an image again renews that time, so one a card is about to refer to again is not taken.
- **`hm_snapshots`** (`kind`, `model_id`, `body`, `read_at`) is what a source's poll read, as the source gave it, for the datasource to answer the current-state queries from ([azure-source.md](azure-source.md#the-poll)). Kind `models` (model ID empty) is the source's model list and kind `model` one model's entities with their states and signals, and its relationships; `body` is JSON that the app stores without reading (`LONGTEXT` on MySQL), `read_at` when the poll read it. The recorder replaces a model's row each minute and deletes the rows of models the list no longer has. Kind `custom-states` (model: the custom model's ID) is the custom evaluator's current states of one model: a JSON map of entity name to `{state, changed, signals}`, `read_at` the time they were evaluated; the evaluator replaces it when the states changed and every 30 s, and every replica reads it ([custom-health-models.md](custom-health-models.md#evaluator)). The history tables above are the past; this is the present.

- **`hm_settled`** (`series`, `window_start`, `window_end`, `source`, `model_id`, `entity_key`, `signal_key`, `kind`, `version`, `stored_at`, `body`) is what a source returned for a time window that has settled, so the source is not asked for it again ([settled reads](#settled-reads)). A series is the source, model (`model_id`: `ModelKey`, as in `hm_incidents`), entity and signal (lower case; Resource Health events have the resource ID as the entity and no model), the kind of read and the version of the definition the reply depends on; `series` is the SHA-256 of those parts, so the primary key `(series, window_start)` is short on every engine, and the readable columns serve the model prune (`model_id`) and the retention (`window_end`). A window is one row, written whole in one statement; `body` is the reply as JSON (`LONGTEXT` on MySQL) that the app stores without reading.

The primary keys, `(model_id, entity_id, occurred_at)` and `(model_id, entity_id, signal_name, occurred_at)`, serve "the transitions in a window, and the last one before it" for one entity or signal. A row is identified by its key, so storing it again stores nothing, and the first row stored for an instant stays. The tables are prefixed `hm_`, because the database may be shared.

The database has no days and no time zones: times are UTC microseconds since the Unix epoch, `BIGINT` on every engine, and a per-day view is worked out at query time, in Grafana's time zone. IDs are limited on every engine to the MySQL columns' sizes: model 400, entity 200, signal 100 characters.

## Reading

An entity's history is read as in Azure: its last transition at or before the start of the window, and the transitions in the window. The datasource never opens the database; it asks the app:

| Model | How the datasource reads |
| --- | --- |
| Custom | `custom/history`: the evaluator reads `hm_history` (an entity) and `hm_signal_history` (a signal's changes, and the latest result). |
| Azure Monitor | `history/entity`: the app answers from `hm_history` when the entity is recorded from the start of the window (`first_seen`) up to now (`last_seen` less than 5 minutes ago), with both times. The recorder confirms an entity once a minute, so a window that ends within 2 minutes after `last_seen` is answered by the record; one that ends later (a poll that is late or stopped) gets Azure's tail from 5 minutes before `last_seen` (one `getHistory` read). Otherwise, and when the app can't answer, the source asks Azure (within 30 days). The datasource keeps an answer 15 s. The signal value curves always come from Azure. The current state (the model list, the entities, relationships, states and signals) is read from `hm_snapshots`: `snapshot?kind&model`, answered with the stored document and its read time; the datasource keeps an answer 5 s, and asks Azure only for a model with no snapshot. |

## Settled reads

What a source returned for a past time doesn't change once late points are in. `healthmodels.ReadSettled` (`pkg/engine/healthmodels/settled.go`) is the one reader every source uses for it: a read splits its range into windows aligned to the epoch, asks the store (`hm_settled`) for the windows that ended more than the source's settle time ago, asks the source only for the windows the store lacks and for the live edge, and stores each settled window as soon as the call that read it has succeeded. Neighboring windows the source can answer in one call (annotations, metrics) are read in one call (`ReadSettledRuns`), so a cold read of a range costs the calls it cost without the store. The datasource reaches the store through the app, as it does the other records: `GET settled` and `PUT settled` (`pkg/features/settled`), for the datasource's service account only.

| Read | Source | Window | Settled after | Version |
| --- | --- | --- | --- | --- |
| Signal history (`getSignalHistory`) | Azure | 12 h | 10 min | none: the points are what the model evaluated |
| Log Analytics chart (a replayed point) | Azure | the point | 15 min (logs arrive late) | hash of workspace, query, value column, time grain |
| Metric chart | Azure | 96 buckets | 15 min | hash of resource, namespace, metric, aggregation, filter, time grain, chosen grain |
| Data annotations (`getDataAnnotations`) | Azure | a day | 10 min (a note's time is when it was created) | none |
| Resource Health events | Azure | a day | 10 min | none |

A window is one row, written whole in one statement, and only when its answer is complete (a window the API paged past its limit, a point that failed for a transient reason, a point with no value less than 6 hours old, which may be an ingestion delay, is not stored): a stop or a failed read leaves no half-read window, and a window that is there is complete; one that was stored before a later window of the read failed stays, because the next read needs it. A window is found by its start and its end. A stored window keeps its body: the first read that settled it stays, which is why the table is exempt from the one-writer rule: any replica may write it, because a write inserts whole rows that are ignored when the row is there, and two replicas that read the same settled window store the same reply. A signal whose definition changes (its query, workspace or grain) is another series, because the chart's version is part of the key, and starts fresh. The retention cuts windows by their end with the history (`historyRetention`, in `Prune`), and a model that is gone (the poll's list no longer has it) takes its windows: the recorder calls `ForgetSettledOfGone` before it forgets the snapshots it finds the model by. A store that can't be reached costs the source's calls and nothing more: the datasource keeps a failed call in mind for 30 s. The live edge keeps its short in-memory layers (the whole annotation read for 2 minutes, the point of a Log Analytics chart being asked at once). Custom models read their data from the plugin's database already, and their signal charts run in the viewer's browser on the signal's own datasource, so they don't use the store.

## Retention

The setting `historyRetention` of the app (provisioned from `GRAFANA_HISTORY_RETENTION`, Grafana's duration form: `400d`, `12M`; default 400 days; `0` keeps everything) says how long the history is kept. The instance that holds the state prunes every hour, the settled reads (`hm_settled`) with it, by the window's end. For each entity and signal the last row before the cut stays: it is the state the retained window starts in. The entities' `first_seen` moves to the cut (the record is complete from there on), and an entity not seen since the cut is forgotten with its rows.

The alert events have their own setting, `timelineRetention` (`GRAFANA_TIMELINE_RETENTION`, the same form, default 400 days, never shorter than `recordsRetention`, shown on the Database tab as Timeline kept): the instance holding the lock forgets the events older than it every hour, with the images no event and no card's record refers to any more. The records have their own setting, `recordsRetention` (`GRAFANA_RECORDS_RETENTION`, the same form, default 90 days, `0` keeps them, shown on the Database tab as Records kept). `Records` (`pkg/engine/notify/records`) is the one place that forgets them: on each save it drops from memory the cards closed, the mutes ended and the deliveries made longer ago than that, and the flush deletes their documents, so nothing writes a dropped record again. Ended maintenance windows go the same way with `historyRetention`, because they explain gaps in the objective. Open cards, mutes in force and intents (an intent is a post in flight, settled when the lock is taken) are never deleted. Only the instance holding the lock writes, so only it forgets.

## Engines

| Engine | Driver | Notes |
| --- | --- | --- |
| SQLite (default) | `modernc.org/sqlite` | A file, `healthmodels.db`, at `sqlitePath`. WAL mode (`synchronous=NORMAL`) and a pool of up to 4 connections: reads go on while one connection writes; writers take turns (`_txlock=immediate`, `busy_timeout`). A new file is made with `auto_vacuum = incremental`: a prune gives the pages it freed back to the file (up to 2,000 pages at a time); a file made by an earlier version keeps its mode. WAL adds `healthmodels.db-wal` and `healthmodels.db-shm` beside the file: a backup copies all three files, or runs `sqlite3 healthmodels.db ".backup <file>"`. Only for a local disk: SQLite's locking, and WAL's shared memory, are not reliable on a network share. A deployment whose data folder is a share, or with more than one Grafana, uses PostgreSQL or MySQL, the same server as Grafana's database with a database of its own. |
| PostgreSQL | `github.com/jackc/pgx/v5` | `sslmode` from the config. |
| MySQL | `github.com/go-sql-driver/mysql` | 8.0 or later (the incident numbers need `AUTO_INCREMENT` that survives a restart). `utf8mb4`, binary collation for IDs; `tls` from the config. |

All three are pure Go: the backends build with CGO off for every OS. The licenses are BSD-3-Clause, MIT and MPL-2.0 (used unmodified). Linking them adds about 8 MB to the app backend (32.1 MB to 40.1 MB, linux/arm64, stripped).

SQL is written once with `?` placeholders; `Engine.bind` numbers them for PostgreSQL. Insert-or-ignore is `ON CONFLICT DO NOTHING` (SQLite, PostgreSQL) and `ON DUPLICATE KEY UPDATE` on the first column (MySQL); an entity that is seen again is updated in a second statement, with `CASE` for the earlier `first_seen` and the later `last_seen`. Column types differ per engine, so each engine has its own migration files.

## Migrations

The files are `migrations/<engine>/NNNN_name.sql`, embedded in the binary, numbered from 1 without gaps. `Open` applies the ones not recorded in `hm_schema_migrations` (version, name, applied at) and refuses a database whose version is newer than the binary's.

## Two instances starting at once

A settings save starts a new app instance and disposes the old one 5 s later, so two instances open the database together. Each `Open` takes an engine lock before it reads `hm_schema_migrations`, so a migration runs once:

| Engine | Lock | Migration |
| --- | --- | --- |
| SQLite | `BEGIN IMMEDIATE`, the file's write lock; the other waits (`busy_timeout`) | In that transaction, rolled back on failure. |
| PostgreSQL | `pg_advisory_lock` on the connection | A transaction per migration. |
| MySQL | `GET_LOCK`, 60 s | No transaction (its DDL commits). Each migration must be safe to run again: it checks `information_schema` itself before a `CREATE INDEX` or `ADD COLUMN` (MySQL 8 has no `IF NOT EXISTS` for them), so a crash between the DDL and the record is repaired by the next start. |

The second instance waits, finds the migration recorded and applies nothing. When the lock can't be released, `Open` returns the error and discards the connection instead of pooling it.

## Settings and lifecycle

The settings are the app's `jsonData.database` (`engine`, `host`, `port`, `name`, `user`, `sslMode`, `sqlitePath`) and the secret `databasePassword`, provisioned from `GRAFANA_DB_*` ([docs/reference/settings.md](../../reference/settings.md#database)). An empty engine is SQLite; with no `sqlitePath` and no server the plugin has no database and says so (the plugin process doesn't get Grafana's data path, so the file's place is a setting: the compose file and the examples' image provision `/var/lib/grafana/healthmodels.db`, never the plugin's own folder, which an update replaces). The datasource does not connect: when it needs data, it asks the app.

`pkg/platform/settings` parses the settings and `pkg/platform/dbsetup` opens the database in the background when an instance starts, so a slow server doesn't hold the app back. A failed open (wrong settings, server down, a schema newer than the binary) is logged and shown on the Database tab; the app runs without the database, and the next instance tries again.

A settings save makes a new instance every time, so the connection is shared by the process: one `*db.DB` per set of settings (engine, host, port, name, user, a hash of the password, TLS, file), counted by the instances using it. A new instance with the same settings uses the open database, with no reconnect and no migration run. Changed settings open a second database, and each is closed when its last instance is disposed.

`GET /connections` carries `database`: the engine, where (the file, or host and name, never the user or password), the schema version and whether a ping answers.

## Tests

`go test ./pkg/engine/db` runs the whole suite on SQLite in a temporary folder. The same suite and the concurrent start run against servers with the build tag `dbintegration`, when `AZXMOD_TEST_POSTGRES` and `AZXMOD_TEST_MYSQL` are set to `host:port/database/user/password` of an empty database:

    docker run --rm -d --name hmdb-pg -e POSTGRES_PASSWORD=pw -e POSTGRES_DB=hm -p 54329:5432 postgres:17
    docker run --rm -d --name hmdb-my -e MYSQL_ROOT_PASSWORD=pw -e MYSQL_DATABASE=hm -p 33069:3306 mysql:8
    AZXMOD_TEST_POSTGRES=127.0.0.1:54329/hm/postgres/pw AZXMOD_TEST_MYSQL=127.0.0.1:33069/hm/root/pw \
      go -C plugin test -tags dbintegration ./pkg/engine/db ./pkg/engine/state

`./pkg/engine/state` runs its store, lease and fence tests on memory and SQLite, and on the servers the same ones (`TestOnServers`). CI has no Docker and runs the SQLite tests only.
