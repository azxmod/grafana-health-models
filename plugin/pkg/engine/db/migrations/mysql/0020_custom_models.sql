-- The custom models made through the API (docs/reference/custom-models-api.md): one document per model, by its name.
CREATE TABLE IF NOT EXISTS hm_custom_models (
    model_name  VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    rev         BIGINT NOT NULL,
    changed_at  BIGINT NOT NULL,
    data        LONGTEXT CHARACTER SET utf8mb4 NOT NULL,
    PRIMARY KEY (model_name)
) ENGINE = InnoDB;
INSERT IGNORE INTO hm_state_gen (kind, gen) VALUES ('custommodel', 0);
