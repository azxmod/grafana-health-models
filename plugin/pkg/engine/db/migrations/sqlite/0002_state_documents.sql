CREATE TABLE hm_documents (
    kind       TEXT    NOT NULL,
    doc_key    TEXT    NOT NULL,
    rev        INTEGER NOT NULL,
    data       TEXT    NOT NULL,
    changed_at INTEGER NOT NULL,
    PRIMARY KEY (kind, doc_key)
) WITHOUT ROWID;

CREATE TABLE hm_lease (
    name       TEXT    NOT NULL PRIMARY KEY,
    holder     TEXT    NOT NULL,
    expires_at INTEGER NOT NULL
) WITHOUT ROWID;
