-- The alert notifications a replica without the plugin's state received (docs/hosting/replicas.md): stored before they are
-- answered, taken in order by the instance that holds the state, deleted once handled.
CREATE TABLE IF NOT EXISTS hm_notify_inbox (
    id           BIGINT   NOT NULL AUTO_INCREMENT,
    received_at  BIGINT   NOT NULL,
    external_url TEXT CHARACTER SET utf8mb4 NOT NULL,
    body         LONGTEXT CHARACTER SET utf8mb4 NOT NULL,
    PRIMARY KEY (id)
) ENGINE = InnoDB;
