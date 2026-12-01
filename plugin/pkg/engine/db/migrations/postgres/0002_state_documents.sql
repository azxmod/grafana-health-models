CREATE TABLE hm_documents (
    kind       TEXT   NOT NULL,
    doc_key    TEXT   NOT NULL,
    rev        BIGINT NOT NULL,
    data       TEXT   NOT NULL,
    changed_at BIGINT NOT NULL,
    PRIMARY KEY (kind, doc_key)
);

CREATE TABLE hm_lease (
    name       TEXT   NOT NULL PRIMARY KEY,
    holder     TEXT   NOT NULL,
    expires_at BIGINT NOT NULL
);
