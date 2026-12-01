-- What happened to an alert, one row per event (fired, posted, muted, resolved, and so on), written when it happens. An
-- alert is its model, entity and the time it fired (milliseconds, 0 when unknown); event_key (a hash of the event's
-- natural key) makes an event that is written twice (a retry) one row.
CREATE TABLE IF NOT EXISTS hm_alert_events (
    model_id    VARCHAR(400) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    entity_id   VARCHAR(200) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    fired_at    BIGINT       NOT NULL,
    event_key   VARCHAR(64)  CHARACTER SET ascii NOT NULL,
    occurred_at BIGINT       NOT NULL,
    kind        VARCHAR(32)  NOT NULL,
    actor       VARCHAR(400) CHARACTER SET utf8mb4 NOT NULL,
    card_key    TEXT CHARACTER SET utf8mb4 NOT NULL,
    team        VARCHAR(200) CHARACTER SET utf8mb4 NOT NULL,
    detail      TEXT CHARACTER SET utf8mb4 NOT NULL,
    picture_id  VARCHAR(64)  CHARACTER SET ascii NOT NULL,
    PRIMARY KEY (model_id, entity_id, fired_at, event_key)
) ENGINE = InnoDB;
