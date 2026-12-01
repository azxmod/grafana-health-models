-- The tree pictures of the alerts' cards and timelines, by the hash of the PNG: a card's record and the timeline's
-- events refer to a picture by its id, so a picture drawn once is kept once.
CREATE TABLE IF NOT EXISTS hm_pictures (
    id      VARCHAR(64) CHARACTER SET ascii NOT NULL,
    theme   VARCHAR(16) CHARACTER SET ascii NOT NULL,
    png     MEDIUMBLOB  NOT NULL,
    width   INT         NOT NULL,
    height  INT         NOT NULL,
    size    INT         NOT NULL,
    created BIGINT      NOT NULL,
    PRIMARY KEY (id)
) ENGINE = InnoDB;
