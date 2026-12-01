-- The alert timeline's tables again, in the shape the reads need (the old events and images are dropped, the incidents carried over). An alert is its model, its
-- entity (entity_key: lower case; entity_id is the name as the events spell it) and the time its incident opened
-- (opened_at, microseconds, 0 when unknown); event_key (a hash of the event's natural key) makes an event that is written
-- twice (a retry) one row. The indexes are part of each CREATE TABLE: a migration run again drops and makes them whole.
DROP TABLE IF EXISTS hm_alert_events;
DROP TABLE IF EXISTS hm_pictures;
DROP TABLE IF EXISTS hm_images;
RENAME TABLE hm_incidents TO hm_incidents_old;
CREATE TABLE hm_alert_events (
    model_id    VARCHAR(400) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    entity_key  VARCHAR(200) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    opened_at   BIGINT       NOT NULL,
    event_key   VARCHAR(64)  CHARACTER SET ascii NOT NULL,
    entity_id   VARCHAR(200) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    occurred_at BIGINT       NOT NULL,
    kind        VARCHAR(32)  NOT NULL,
    actor       VARCHAR(400) CHARACTER SET utf8mb4 NOT NULL,
    card_key    TEXT CHARACTER SET utf8mb4 NOT NULL,
    team        VARCHAR(200) CHARACTER SET utf8mb4 NOT NULL,
    image_id    VARCHAR(64)  CHARACTER SET ascii NOT NULL,
    detail      MEDIUMTEXT CHARACTER SET utf8mb4 NOT NULL,
    PRIMARY KEY (model_id, entity_key, opened_at, event_key),
    KEY hm_alert_events_opened_at (model_id, opened_at),
    KEY hm_alert_events_occurred_at (occurred_at),
    KEY hm_alert_events_image_id (image_id)
) ENGINE = InnoDB;
-- The running number of each incident, one for all models. An incident is its model (model_id: the model's key, lower
-- case; model_ref is the ID as first written), entity (lower case) and the time its card opened (whole seconds, as
-- microseconds): the number is made the first time the key is asked for and stays the same after. ended_at is when the
-- incident recovered, was resolved or was closed (0 while it is open), so an alert that starts within two minutes of it is
-- the same incident.
CREATE TABLE hm_incidents (
    number     BIGINT       NOT NULL AUTO_INCREMENT,
    model_id   VARCHAR(400) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    model_ref  VARCHAR(400) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    entity_key VARCHAR(200) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    opened_at  BIGINT       NOT NULL,
    ended_at   BIGINT       NOT NULL DEFAULT 0,
    PRIMARY KEY (number),
    UNIQUE KEY hm_incidents_key (model_id, entity_key, opened_at),
    KEY hm_incidents_model_opened_at (model_id, opened_at),
    KEY hm_incidents_opened_at (opened_at)
) ENGINE = InnoDB;
-- The numbers handed out stay with their incidents (open cards carry them): the rows are carried over, and the counter
-- goes on above the largest.
INSERT IGNORE INTO hm_incidents (number, model_id, model_ref, entity_key, opened_at)
    SELECT number, LOWER(TRIM(model_id)), model_id, LOWER(entity_id), fired_at * 1000 FROM hm_incidents_old;
DROP TABLE hm_incidents_old;
-- The tree images of the alerts' cards and timelines, by the hash of the PNG: a card's record and the timeline's events
-- refer to an image by its id, so an image drawn once is kept once. The bytes are the last column.
CREATE TABLE hm_images (
    id         VARCHAR(64) CHARACTER SET ascii NOT NULL,
    theme      VARCHAR(16) CHARACTER SET ascii NOT NULL,
    width      INT         NOT NULL,
    height     INT         NOT NULL,
    size       INT         NOT NULL,
    created_at BIGINT      NOT NULL,
    png        MEDIUMBLOB  NOT NULL,
    PRIMARY KEY (id),
    KEY hm_images_created_at (created_at)
) ENGINE = InnoDB;
