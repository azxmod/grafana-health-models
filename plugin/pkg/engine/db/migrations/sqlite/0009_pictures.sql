-- The tree pictures of the alerts' cards and timelines, by the hash of the PNG: a card's record and the timeline's
-- events refer to a picture by its id, so a picture drawn once is kept once.
CREATE TABLE hm_pictures (
    id      TEXT    NOT NULL PRIMARY KEY,
    theme   TEXT    NOT NULL,
    png     BLOB    NOT NULL,
    width   INTEGER NOT NULL,
    height  INTEGER NOT NULL,
    size    INTEGER NOT NULL,
    created INTEGER NOT NULL
);
