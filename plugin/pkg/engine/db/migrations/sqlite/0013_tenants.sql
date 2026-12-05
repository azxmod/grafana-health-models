CREATE TABLE IF NOT EXISTS hm_tenants (
    tenant_key  TEXT NOT NULL,
    rev         INTEGER NOT NULL,
    changed_at  INTEGER NOT NULL,
    data        TEXT NOT NULL,
    PRIMARY KEY (tenant_key)
) WITHOUT ROWID;
