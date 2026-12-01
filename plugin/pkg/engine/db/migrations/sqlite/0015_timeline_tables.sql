-- The alert timeline's tables again, in the shape the reads need (the old events and images are dropped, the incidents carried over). An alert is its model, its
-- entity (entity_key: lower case; entity_id is the name as the events spell it) and the time its incident opened
-- (opened_at, microseconds, 0 when unknown); event_key (a hash of the event's natural key) makes an event that is written
-- twice (a retry) one row.
DROP TABLE IF EXISTS hm_alert_events;
DROP TABLE IF EXISTS hm_pictures;
DROP TABLE IF EXISTS hm_images;
ALTER TABLE hm_incidents RENAME TO hm_incidents_old;
CREATE TABLE hm_alert_events (
    model_id    TEXT    NOT NULL,
    entity_key  TEXT    NOT NULL,
    opened_at   INTEGER NOT NULL,
    event_key   TEXT    NOT NULL,
    entity_id   TEXT    NOT NULL,
    occurred_at INTEGER NOT NULL,
    kind        TEXT    NOT NULL,
    actor       TEXT    NOT NULL,
    card_key    TEXT    NOT NULL,
    team        TEXT    NOT NULL,
    image_id    TEXT    NOT NULL,
    detail      TEXT    NOT NULL,
    PRIMARY KEY (model_id, entity_key, opened_at, event_key)
) WITHOUT ROWID;
-- The model's incidents in a time range (the History view), the records retention, and the images no event shows.
CREATE INDEX hm_alert_events_opened_at ON hm_alert_events (model_id, opened_at);
CREATE INDEX hm_alert_events_occurred_at ON hm_alert_events (occurred_at);
CREATE INDEX hm_alert_events_image_id ON hm_alert_events (image_id);
-- The running number of each incident, one for all models. An incident is its model (model_id: the model's key, lower
-- case; model_ref is the ID as first written), entity (lower case) and the time its card opened (whole seconds, as
-- microseconds): the number is made the first time the key is asked for and stays the same after. ended_at is when the
-- incident recovered, was resolved or was closed (0 while it is open), so an alert that starts within two minutes of it is
-- the same incident.
CREATE TABLE hm_incidents (
    number     INTEGER PRIMARY KEY AUTOINCREMENT,
    model_id   TEXT    NOT NULL,
    model_ref  TEXT    NOT NULL,
    entity_key TEXT    NOT NULL,
    opened_at  INTEGER NOT NULL,
    ended_at   INTEGER NOT NULL DEFAULT 0,
    UNIQUE (model_id, entity_key, opened_at)
);
CREATE INDEX hm_incidents_model_opened_at ON hm_incidents (model_id, opened_at);
CREATE INDEX hm_incidents_opened_at ON hm_incidents (opened_at);
-- The numbers handed out stay with their incidents (open cards carry them): the rows are carried over, and the counter
-- goes on above the old one.
INSERT INTO hm_incidents (number, model_id, model_ref, entity_key, opened_at)
    SELECT number, LOWER(TRIM(model_id)), model_id, LOWER(entity_id), fired_at * 1000 FROM hm_incidents_old WHERE 1 = 1
    ON CONFLICT DO NOTHING;
DELETE FROM sqlite_sequence WHERE name = 'hm_incidents';
INSERT INTO sqlite_sequence (name, seq) SELECT 'hm_incidents', COALESCE(MAX(seq), 0) FROM sqlite_sequence WHERE name = 'hm_incidents_old';
DROP TABLE hm_incidents_old;
-- The tree images of the alerts' cards and timelines, by the hash of the PNG: a card's record and the timeline's events
-- refer to an image by its id, so an image drawn once is kept once. The bytes are the last column.
CREATE TABLE hm_images (
    id         TEXT    NOT NULL PRIMARY KEY,
    theme      TEXT    NOT NULL,
    width      INTEGER NOT NULL,
    height     INTEGER NOT NULL,
    size       INTEGER NOT NULL,
    created_at INTEGER NOT NULL,
    png        BLOB    NOT NULL
);
CREATE INDEX hm_images_created_at ON hm_images (created_at);
