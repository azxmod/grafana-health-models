-- One table per kind of document: key, rev, changed_at and the JSON, and a column only where a query needs it (a model's
-- owner, a window's start and end, when a card closed or a mute ended). pkg/engine/state moves the rows of hm_documents
-- into them (MoveDocuments) and drops it.

CREATE TABLE IF NOT EXISTS hm_models (
    model_key   VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    rev         BIGINT NOT NULL,
    changed_at  BIGINT NOT NULL,
    data        LONGTEXT CHARACTER SET utf8mb4 NOT NULL,
    owner       VARCHAR(200) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL DEFAULT '',
    INDEX hm_models_owner (owner),
    PRIMARY KEY (model_key)
) ENGINE = InnoDB;

CREATE TABLE IF NOT EXISTS hm_teams (
    team_id     VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    rev         BIGINT NOT NULL,
    changed_at  BIGINT NOT NULL,
    data        LONGTEXT CHARACTER SET utf8mb4 NOT NULL,
    PRIMARY KEY (team_id)
) ENGINE = InnoDB;

CREATE TABLE IF NOT EXISTS hm_resource_types (
    catalog     VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    rev         BIGINT NOT NULL,
    changed_at  BIGINT NOT NULL,
    data        LONGTEXT CHARACTER SET utf8mb4 NOT NULL,
    PRIMARY KEY (catalog)
) ENGINE = InnoDB;

CREATE TABLE IF NOT EXISTS hm_maintenance (
    window_id   VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    rev         BIGINT NOT NULL,
    changed_at  BIGINT NOT NULL,
    data        LONGTEXT CHARACTER SET utf8mb4 NOT NULL,
    start_at    BIGINT NOT NULL DEFAULT 0,
    end_at      BIGINT NOT NULL DEFAULT 0,
    INDEX hm_maintenance_end_at (end_at),
    PRIMARY KEY (window_id)
) ENGINE = InnoDB;

CREATE TABLE IF NOT EXISTS hm_mutes (
    mute_group  VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    rev         BIGINT NOT NULL,
    changed_at  BIGINT NOT NULL,
    data        LONGTEXT CHARACTER SET utf8mb4 NOT NULL,
    ended_at    BIGINT NOT NULL DEFAULT 0,
    INDEX hm_mutes_ended_at (ended_at),
    PRIMARY KEY (mute_group)
) ENGINE = InnoDB;

CREATE TABLE IF NOT EXISTS hm_cards (
    card_key    VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    rev         BIGINT NOT NULL,
    changed_at  BIGINT NOT NULL,
    data        LONGTEXT CHARACTER SET utf8mb4 NOT NULL,
    closed_at   BIGINT NOT NULL DEFAULT 0,
    INDEX hm_cards_closed_at (closed_at),
    PRIMARY KEY (card_key)
) ENGINE = InnoDB;

CREATE TABLE IF NOT EXISTS hm_intents (
    intent_key  VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    rev         BIGINT NOT NULL,
    changed_at  BIGINT NOT NULL,
    data        LONGTEXT CHARACTER SET utf8mb4 NOT NULL,
    INDEX hm_intents_changed_at (changed_at),
    PRIMARY KEY (intent_key)
) ENGINE = InnoDB;

CREATE TABLE IF NOT EXISTS hm_deliveries (
    delivery_key VARCHAR(600) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    rev         BIGINT NOT NULL,
    changed_at  BIGINT NOT NULL,
    data        LONGTEXT CHARACTER SET utf8mb4 NOT NULL,
    INDEX hm_deliveries_changed_at (changed_at),
    PRIMARY KEY (delivery_key)
) ENGINE = InnoDB;
