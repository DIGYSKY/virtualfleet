-- Scripts that run at fixed times, when something happens or when someone asks (ADR-0051).
CREATE TABLE routines (
    id          TEXT    PRIMARY KEY,
    name        TEXT    NOT NULL UNIQUE,
    description TEXT    NOT NULL DEFAULT '',
    work        TEXT    NOT NULL, -- encrypted: the script, with its values and its secrets
    config      TEXT    NOT NULL,
    created_at  INTEGER NOT NULL,
    last_due_at INTEGER -- the last time that was dealt with
) STRICT;

CREATE TABLE executions (
    id          TEXT    PRIMARY KEY, -- also the name of its log
    routine_id  TEXT    NOT NULL REFERENCES routines (id) ON DELETE CASCADE,
    number      INTEGER NOT NULL,
    cause       TEXT    NOT NULL,
    reason      TEXT    NOT NULL DEFAULT '', -- who asked, or what happened
    details     TEXT    NOT NULL DEFAULT '{}', -- of what happened, for the script
    status      TEXT    NOT NULL,
    error       TEXT    NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL,
    started_at  INTEGER,
    finished_at INTEGER,
    UNIQUE (routine_id, number)
) STRICT;
