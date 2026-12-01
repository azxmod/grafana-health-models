CREATE TABLE IF NOT EXISTS hm_tenants (
    tenant_key  TEXT NOT NULL,
    rev         BIGINT NOT NULL,
    changed_at  BIGINT NOT NULL,
    data        TEXT NOT NULL,
    PRIMARY KEY (tenant_key)
);
