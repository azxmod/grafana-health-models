-- The running number of each incident, one for all models. An incident is its model, entity (lower case) and the time its
-- card opened (milliseconds): the number is made the first time the key is asked for and stays the same after, so a
-- notification posted twice by a restart has one number. A gap is fine, a duplicate never (the number is the key's own
-- row id, which the database hands out once).
CREATE TABLE IF NOT EXISTS hm_incidents (
    number    BIGINT       NOT NULL AUTO_INCREMENT,
    model_id  VARCHAR(400) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    entity_id VARCHAR(200) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    fired_at  BIGINT       NOT NULL,
    PRIMARY KEY (number),
    UNIQUE KEY hm_incidents_key (model_id, entity_id, fired_at)
) ENGINE = InnoDB;
