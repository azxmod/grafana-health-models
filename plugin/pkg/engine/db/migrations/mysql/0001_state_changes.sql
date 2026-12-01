CREATE TABLE IF NOT EXISTS hm_state_changes (
    model_id  VARCHAR(400) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    entity_id VARCHAR(200) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    at_us     BIGINT      NOT NULL,
    state     VARCHAR(16) NOT NULL,
    source    VARCHAR(32) NOT NULL,
    PRIMARY KEY (model_id, entity_id, at_us),
    INDEX hm_state_changes_model_at (model_id, at_us)
) ENGINE = InnoDB;
