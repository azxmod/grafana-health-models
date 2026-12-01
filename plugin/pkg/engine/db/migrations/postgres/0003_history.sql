DROP TABLE IF EXISTS hm_state_changes;

-- getHistory: an entity's transitions. The key is the index for "the window, and the last one before it".
CREATE TABLE hm_history (
    model_id       TEXT   NOT NULL,
    entity_id      TEXT   NOT NULL,
    occurred_at    BIGINT NOT NULL,
    previous_state TEXT   NOT NULL,
    new_state      TEXT   NOT NULL,
    reason         TEXT   NOT NULL,
    PRIMARY KEY (model_id, entity_id, occurred_at)
);

-- getSignalHistory: the points where a signal's state changes.
CREATE TABLE hm_signal_history (
    model_id           TEXT   NOT NULL,
    entity_id          TEXT   NOT NULL,
    signal_name        TEXT   NOT NULL,
    occurred_at        BIGINT NOT NULL,
    health_state       TEXT   NOT NULL,
    value              DOUBLE PRECISION,
    additional_context TEXT   NOT NULL,
    PRIMARY KEY (model_id, entity_id, signal_name, occurred_at)
);

-- The model's entities as last seen. first_seen is where the entity's history is complete from.
CREATE TABLE hm_entities (
    model_id         TEXT   NOT NULL,
    entity_id        TEXT   NOT NULL,
    display_name     TEXT   NOT NULL,
    health_objective DOUBLE PRECISION,
    parent           TEXT   NOT NULL,
    first_seen       BIGINT NOT NULL,
    last_seen        BIGINT NOT NULL,
    reconciled_at    BIGINT NOT NULL,
    PRIMARY KEY (model_id, entity_id)
);
