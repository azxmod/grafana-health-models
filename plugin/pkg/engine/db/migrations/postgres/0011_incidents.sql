-- The running number of each incident, one for all models. An incident is its model, entity (lower case) and the time its
-- card opened (milliseconds): the number is made the first time the key is asked for and stays the same after, so a
-- notification posted twice by a restart has one number. A gap is fine, a duplicate never (the number is the key's own
-- row id, which the database hands out once).
CREATE TABLE hm_incidents (
    number    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    model_id  TEXT   NOT NULL,
    entity_id TEXT   NOT NULL,
    fired_at  BIGINT NOT NULL,
    UNIQUE (model_id, entity_id, fired_at)
);
