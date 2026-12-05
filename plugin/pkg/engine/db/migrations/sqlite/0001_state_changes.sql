CREATE TABLE hm_state_changes (
    model_id  TEXT    NOT NULL,
    entity_id TEXT    NOT NULL,
    at_us     INTEGER NOT NULL,
    state     TEXT    NOT NULL,
    source    TEXT    NOT NULL,
    PRIMARY KEY (model_id, entity_id, at_us)
) WITHOUT ROWID;

CREATE INDEX hm_state_changes_model_at ON hm_state_changes (model_id, at_us);
