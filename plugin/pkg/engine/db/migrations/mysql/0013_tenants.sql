CREATE TABLE IF NOT EXISTS hm_tenants (
    tenant_key  VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    rev         BIGINT NOT NULL,
    changed_at  BIGINT NOT NULL,
    data        LONGTEXT CHARACTER SET utf8mb4 NOT NULL,
    PRIMARY KEY (tenant_key)
) ENGINE = InnoDB;
