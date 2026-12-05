-- What a source's poll read of a model (the model list, and each model's entities with their states and signals, and
-- relationships), as the source gave it, for the datasource to answer the current-state queries from.
CREATE TABLE IF NOT EXISTS hm_snapshots (
    kind     VARCHAR(16)  CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    model_id VARCHAR(400) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    body     LONGTEXT CHARACTER SET utf8mb4 NOT NULL,
    read_at  BIGINT       NOT NULL,
    PRIMARY KEY (kind, model_id)
) ENGINE = InnoDB;
