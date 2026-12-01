-- The alert notifications a replica without the plugin's state received (docs/hosting/replicas.md): stored before they are
-- answered, taken in order by the instance that holds the state, deleted once handled.
CREATE TABLE hm_notify_inbox (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    received_at  INTEGER NOT NULL,
    external_url TEXT    NOT NULL,
    body         TEXT    NOT NULL
);
