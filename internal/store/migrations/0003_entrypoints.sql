-- A replica is an instance that copies another one, its origin.
ALTER TABLE instances ADD COLUMN origin_id TEXT;

CREATE TABLE entrypoints (
    id         TEXT    PRIMARY KEY,
    name       TEXT    NOT NULL UNIQUE,
    target_id  TEXT    NOT NULL REFERENCES instances (id) ON DELETE CASCADE,
    spec       TEXT    NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;

-- The certificates, with their private keys. The file is only readable by its
-- owner.
CREATE TABLE certificates (
    entrypoint_id TEXT PRIMARY KEY REFERENCES entrypoints (id) ON DELETE CASCADE,
    chain         TEXT NOT NULL,
    key           TEXT NOT NULL
) STRICT;

-- The instances that Amiral scales by itself.
CREATE TABLE scalings (
    instance_id TEXT PRIMARY KEY REFERENCES instances (id) ON DELETE CASCADE,
    spec        TEXT NOT NULL
) STRICT;
