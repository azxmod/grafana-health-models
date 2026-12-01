-- One table per kind of document: key, rev, changed_at and the JSON, and a column only where a query needs it (a model's
-- owner, a window's start and end, when a card closed or a mute ended). pkg/engine/state moves the rows of hm_documents
-- into them (MoveDocuments) and drops it.

CREATE TABLE IF NOT EXISTS hm_models (
    model_key   TEXT NOT NULL,
    rev         INTEGER NOT NULL,
    changed_at  INTEGER NOT NULL,
    data        TEXT NOT NULL,
    owner       TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (model_key)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS hm_models_owner ON hm_models (owner);

CREATE TABLE IF NOT EXISTS hm_teams (
    team_id     TEXT NOT NULL,
    rev         INTEGER NOT NULL,
    changed_at  INTEGER NOT NULL,
    data        TEXT NOT NULL,
    PRIMARY KEY (team_id)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS hm_resource_types (
    catalog     TEXT NOT NULL,
    rev         INTEGER NOT NULL,
    changed_at  INTEGER NOT NULL,
    data        TEXT NOT NULL,
    PRIMARY KEY (catalog)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS hm_maintenance (
    window_id   TEXT NOT NULL,
    rev         INTEGER NOT NULL,
    changed_at  INTEGER NOT NULL,
    data        TEXT NOT NULL,
    start_at    INTEGER NOT NULL DEFAULT 0,
    end_at      INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (window_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS hm_maintenance_end_at ON hm_maintenance (end_at);

CREATE TABLE IF NOT EXISTS hm_mutes (
    mute_group  TEXT NOT NULL,
    rev         INTEGER NOT NULL,
    changed_at  INTEGER NOT NULL,
    data        TEXT NOT NULL,
    ended_at    INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (mute_group)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS hm_mutes_ended_at ON hm_mutes (ended_at);

CREATE TABLE IF NOT EXISTS hm_cards (
    card_key    TEXT NOT NULL,
    rev         INTEGER NOT NULL,
    changed_at  INTEGER NOT NULL,
    data        TEXT NOT NULL,
    closed_at   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (card_key)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS hm_cards_closed_at ON hm_cards (closed_at);

CREATE TABLE IF NOT EXISTS hm_intents (
    intent_key  TEXT NOT NULL,
    rev         INTEGER NOT NULL,
    changed_at  INTEGER NOT NULL,
    data        TEXT NOT NULL,
    PRIMARY KEY (intent_key)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS hm_intents_changed_at ON hm_intents (changed_at);

CREATE TABLE IF NOT EXISTS hm_deliveries (
    delivery_key TEXT NOT NULL,
    rev         INTEGER NOT NULL,
    changed_at  INTEGER NOT NULL,
    data        TEXT NOT NULL,
    PRIMARY KEY (delivery_key)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS hm_deliveries_changed_at ON hm_deliveries (changed_at);
