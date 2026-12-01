-- The generation of each kind of state document: raised in the transaction of every write of the kind, so an instance
-- that doesn't hold the lock reads again only the kinds whose number moved.
CREATE TABLE IF NOT EXISTS hm_state_gen (
    kind  TEXT NOT NULL,
    gen   INTEGER NOT NULL,
    PRIMARY KEY (kind)
) WITHOUT ROWID;
INSERT OR IGNORE INTO hm_state_gen (kind, gen) VALUES ('model', 0), ('team', 0), ('catalog', 0), ('tenant', 0), ('card', 0), ('mute', 0), ('intent', 0), ('window', 0), ('delivery', 0);
