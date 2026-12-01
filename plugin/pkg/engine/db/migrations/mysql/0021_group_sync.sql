-- The last result of each team's sync from its Entra ID group (pkg/features/groupsync), one row per team, written by the
-- instance that holds the state and read by any: when it ran (microseconds) and what it did, as JSON.
CREATE TABLE IF NOT EXISTS hm_group_sync (
    team_id    VARCHAR(64) CHARACTER SET ascii NOT NULL,
    synced_at  BIGINT      NOT NULL,
    body       LONGTEXT CHARACTER SET utf8mb4 NOT NULL,
    PRIMARY KEY (team_id)
) ENGINE = InnoDB;
