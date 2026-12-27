-- The scripts that set new VMs up (ADR-0032).
CREATE TABLE scripts (
    name        TEXT    PRIMARY KEY,
    description TEXT    NOT NULL DEFAULT '',
    body        TEXT    NOT NULL, -- encrypted
    changed_at  INTEGER NOT NULL
) STRICT;

-- Those that a VM runs, in order. Each keeps its own copy of the script.
CREATE TABLE runs (
    id          TEXT    PRIMARY KEY, -- also the name of its log
    instance_id TEXT    NOT NULL REFERENCES instances (id) ON DELETE CASCADE,
    number      INTEGER NOT NULL,
    script      TEXT    NOT NULL, -- its name
    work        TEXT    NOT NULL, -- encrypted, and empty once it has succeeded
    status      TEXT    NOT NULL CHECK (status IN ('waiting', 'running', 'succeeded', 'failed', 'skipped')),
    error       TEXT    NOT NULL DEFAULT '',
    started_at  INTEGER,
    finished_at INTEGER,
    UNIQUE (instance_id, number)
) STRICT;
