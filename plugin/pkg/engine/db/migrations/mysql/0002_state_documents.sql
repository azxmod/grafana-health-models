CREATE TABLE IF NOT EXISTS hm_documents (
    kind       VARCHAR(32)  CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    doc_key    VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    rev        BIGINT       NOT NULL,
    data       LONGTEXT     CHARACTER SET utf8mb4 NOT NULL,
    changed_at BIGINT       NOT NULL,
    PRIMARY KEY (kind, doc_key)
) ENGINE = InnoDB;

CREATE TABLE IF NOT EXISTS hm_lease (
    name       VARCHAR(64)  CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    holder     VARCHAR(64)  CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    expires_at BIGINT       NOT NULL,
    PRIMARY KEY (name)
) ENGINE = InnoDB;
