-- The custom models made through the API (docs/reference/custom-models-api.md): one document per model, by its name.
CREATE TABLE IF NOT EXISTS hm_custom_models (
    model_name  TEXT NOT NULL,
    rev         BIGINT NOT NULL,
    changed_at  BIGINT NOT NULL,
    data        TEXT NOT NULL,
    PRIMARY KEY (model_name)
);
INSERT INTO hm_state_gen (kind, gen) VALUES ('custommodel', 0) ON CONFLICT DO NOTHING;
