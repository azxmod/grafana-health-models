-- What happened to an alert, one row per event (fired, posted, muted, resolved, and so on), written when it happens. An
-- alert is its model, entity and the time it fired (milliseconds, 0 when unknown); event_key makes an event that is
-- written twice (a retry) one row.
CREATE TABLE hm_alert_events (
    model_id    TEXT    NOT NULL,
    entity_id   TEXT    NOT NULL,
    fired_at    INTEGER NOT NULL,
    event_key   TEXT    NOT NULL,
    occurred_at INTEGER NOT NULL,
    kind        TEXT    NOT NULL,
    actor       TEXT    NOT NULL,
    card_key    TEXT    NOT NULL,
    team        TEXT    NOT NULL,
    detail      TEXT    NOT NULL,
    picture_id  TEXT    NOT NULL,
    PRIMARY KEY (model_id, entity_id, fired_at, event_key)
) WITHOUT ROWID;
