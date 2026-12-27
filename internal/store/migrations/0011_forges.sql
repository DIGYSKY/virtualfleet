-- The accesses to the private repositories, and what to deploy by itself (ADR-0026).
CREATE TABLE forges (
    id         TEXT    PRIMARY KEY,
    name       TEXT    NOT NULL UNIQUE,
    config     TEXT    NOT NULL, -- encrypted
    changed_at INTEGER NOT NULL
) STRICT;

ALTER TABLE releases ADD COLUMN tag TEXT NOT NULL DEFAULT '';

-- What Amiral knows of the repository of an app.
CREATE TABLE watches (
    app_id TEXT PRIMARY KEY REFERENCES apps (id) ON DELETE CASCADE,
    state  TEXT NOT NULL
) STRICT;
