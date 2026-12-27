-- The container volumes that were asked for by name, and not made for one instance
-- (ADR-0038). The directory of a pool, and the one of the volume, may outlive it.
CREATE TABLE volumes (
    id         TEXT    PRIMARY KEY,
    name       TEXT    NOT NULL UNIQUE,
    pool       TEXT    NOT NULL, -- '' where docker keeps its own
    path       TEXT    NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;
