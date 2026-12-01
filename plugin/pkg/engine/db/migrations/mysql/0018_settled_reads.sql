-- What a source returned for a time window that has settled (it ended long enough ago for late points to be in), kept so the
-- source is not asked for it again: signal history, the signal value charts, data annotations, Resource Health events.
-- A series is a source, model (model_id: the model key, lower case), entity, signal, kind of read and the version of the
-- definition the read depends on (series: the SHA-256 of those, so the key is short on every engine); a window is its
-- start (microseconds) and end. A row is written whole, in one statement, after the whole read succeeded: a window that is
-- there is complete.
CREATE TABLE IF NOT EXISTS hm_settled (
    series       CHAR(64)     CHARACTER SET ascii NOT NULL,
    window_start BIGINT       NOT NULL,
    window_end   BIGINT       NOT NULL,
    source       VARCHAR(32)  CHARACTER SET ascii NOT NULL,
    model_id     VARCHAR(400) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    entity_key   VARCHAR(400) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    signal_key   VARCHAR(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    kind         VARCHAR(32)  CHARACTER SET ascii NOT NULL,
    version      VARCHAR(64)  CHARACTER SET ascii NOT NULL,
    stored_at    BIGINT       NOT NULL,
    body         LONGTEXT CHARACTER SET utf8mb4 NOT NULL,
    PRIMARY KEY (series, window_start),
    KEY hm_settled_model_id (model_id),
    KEY hm_settled_window_end (window_end)
) ENGINE = InnoDB;
