DROP TABLE IF EXISTS hm_state_changes;

-- getHistory: an entity's transitions. The key is the index for "the window, and the last one before it".
CREATE TABLE IF NOT EXISTS hm_history (
    model_id       VARCHAR(400) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    entity_id      VARCHAR(200) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    occurred_at    BIGINT       NOT NULL,
    previous_state VARCHAR(16)  NOT NULL,
    new_state      VARCHAR(16)  NOT NULL,
    reason         TEXT CHARACTER SET utf8mb4 NOT NULL,
    PRIMARY KEY (model_id, entity_id, occurred_at)
) ENGINE = InnoDB;

-- getSignalHistory: the points where a signal's state changes.
CREATE TABLE IF NOT EXISTS hm_signal_history (
    model_id           VARCHAR(400) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    entity_id          VARCHAR(200) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    signal_name        VARCHAR(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    occurred_at        BIGINT       NOT NULL,
    health_state       VARCHAR(16)  NOT NULL,
    value              DOUBLE       NULL,
    additional_context TEXT CHARACTER SET utf8mb4 NOT NULL,
    PRIMARY KEY (model_id, entity_id, signal_name, occurred_at)
) ENGINE = InnoDB;

-- The model's entities as last seen. first_seen is where the entity's history is complete from.
CREATE TABLE IF NOT EXISTS hm_entities (
    model_id         VARCHAR(400) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    entity_id        VARCHAR(200) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    display_name     VARCHAR(400) CHARACTER SET utf8mb4 NOT NULL,
    health_objective DOUBLE       NULL,
    parent           VARCHAR(200) CHARACTER SET utf8mb4 NOT NULL,
    first_seen       BIGINT       NOT NULL,
    last_seen        BIGINT       NOT NULL,
    reconciled_at    BIGINT       NOT NULL,
    PRIMARY KEY (model_id, entity_id)
) ENGINE = InnoDB;
