-- What a source's poll read of a model (the model list, and each model's entities with their states and signals, and
-- relationships), as the source gave it, for the datasource to answer the current-state queries from.
CREATE TABLE hm_snapshots (
    kind     TEXT    NOT NULL,
    model_id TEXT    NOT NULL,
    body     TEXT    NOT NULL,
    read_at  INTEGER NOT NULL,
    PRIMARY KEY (kind, model_id)
) WITHOUT ROWID;
