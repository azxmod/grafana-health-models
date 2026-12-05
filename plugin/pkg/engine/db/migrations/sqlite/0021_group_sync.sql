-- The last result of each team's sync from its Entra ID group (pkg/features/groupsync), one row per team, written by the
-- instance that holds the state and read by any: when it ran (microseconds) and what it did, as JSON.
CREATE TABLE hm_group_sync (
    team_id    TEXT    NOT NULL,
    synced_at  INTEGER NOT NULL,
    body       TEXT    NOT NULL,
    PRIMARY KEY (team_id)
);
