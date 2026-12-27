-- The accounts of the registries of images that ask for one (ADR-0024).
CREATE TABLE registries (
    host       TEXT    PRIMARY KEY,
    username   TEXT    NOT NULL,
    password   TEXT    NOT NULL, -- encrypted
    changed_at INTEGER NOT NULL
) STRICT;
