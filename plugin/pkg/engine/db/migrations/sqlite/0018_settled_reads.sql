-- What a source returned for a time window that has settled (it ended long enough ago for late points to be in), kept so the
-- source is not asked for it again: signal history, the signal value charts, data annotations, Resource Health events.
-- A series is a source, model (model_id: the model key, lower case), entity, signal, kind of read and the version of the
-- definition the read depends on (series: the SHA-256 of those, so the key is short on every engine); a window is its
-- start (microseconds) and end. A row is written whole, in one statement, after the whole read succeeded: a window that is
-- there is complete.
CREATE TABLE hm_settled (
    series       TEXT    NOT NULL,
    window_start INTEGER NOT NULL,
    window_end   INTEGER NOT NULL,
    source       TEXT    NOT NULL,
    model_id     TEXT    NOT NULL,
    entity_key   TEXT    NOT NULL,
    signal_key   TEXT    NOT NULL,
    kind         TEXT    NOT NULL,
    version      TEXT    NOT NULL,
    stored_at    INTEGER NOT NULL,
    body         TEXT    NOT NULL,
    PRIMARY KEY (series, window_start)
);
-- A model that is gone takes its rows; the retention cuts by the window's end.
CREATE INDEX hm_settled_model_id ON hm_settled (model_id);
CREATE INDEX hm_settled_window_end ON hm_settled (window_end);
