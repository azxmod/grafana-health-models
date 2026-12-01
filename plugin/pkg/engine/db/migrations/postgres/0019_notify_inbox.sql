-- The alert notifications a replica without the plugin's state received (docs/install/replicas.md): stored before they are
-- answered, taken in order by the instance that holds the state, deleted once handled.
CREATE TABLE hm_notify_inbox (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    received_at  BIGINT NOT NULL,
    external_url TEXT   NOT NULL,
    body         TEXT   NOT NULL
);
