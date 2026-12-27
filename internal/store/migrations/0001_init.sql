CREATE TABLE instances (
    id         TEXT    PRIMARY KEY,
    kind       TEXT    NOT NULL CHECK (kind IN ('vm', 'ctr')),
    name       TEXT    NOT NULL UNIQUE,
    group_name TEXT    NOT NULL,
    spec       TEXT    NOT NULL,
    wanted     TEXT    NOT NULL CHECK (wanted IN ('running', 'stopped')),
    drift      TEXT    NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
) STRICT;

-- No foreign key: an operation outlives the instance it deleted.
CREATE TABLE operations (
    seq           INTEGER PRIMARY KEY AUTOINCREMENT,
    id            TEXT    NOT NULL UNIQUE,
    instance_id   TEXT    NOT NULL,
    instance_name TEXT    NOT NULL,
    kind          TEXT    NOT NULL,
    action        TEXT    NOT NULL,
    params        TEXT    NOT NULL,
    status        TEXT    NOT NULL CHECK (status IN ('pending', 'running', 'succeeded', 'failed')),
    error         TEXT    NOT NULL DEFAULT '',
    created_at    INTEGER NOT NULL,
    finished_at   INTEGER
) STRICT;

CREATE INDEX operations_by_instance ON operations (instance_id, seq);

-- One operation at a time on an instance.
CREATE UNIQUE INDEX operations_open ON operations (instance_id) WHERE status IN ('pending', 'running');
