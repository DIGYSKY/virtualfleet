-- The backups of the instances (ADR-0035). Their files are in the directory of
-- their destination, which can be read again without this table.
CREATE TABLE backup_destinations (
    id         TEXT    PRIMARY KEY,
    name       TEXT    NOT NULL UNIQUE,
    path       TEXT    NOT NULL UNIQUE,
    created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE backup_schedules (
    id             TEXT    PRIMARY KEY,
    name           TEXT    NOT NULL UNIQUE,
    destination_id TEXT    NOT NULL REFERENCES backup_destinations (id),
    config         TEXT    NOT NULL,
    created_at     INTEGER NOT NULL,
    last_run_at    INTEGER
) STRICT;

-- A backup outlives its instance, and the schedule that made it. The backups of the
-- same data, which may go from one VM to the next, are a series.
CREATE TABLE backups (
    id             TEXT    PRIMARY KEY,
    instance_id    TEXT    NOT NULL,
    instance       TEXT    NOT NULL,
    kind           TEXT    NOT NULL,
    group_name     TEXT    NOT NULL,
    destination_id TEXT    NOT NULL REFERENCES backup_destinations (id) ON DELETE CASCADE,
    schedule_id    TEXT    NOT NULL,
    series         TEXT    NOT NULL,
    reason         TEXT    NOT NULL,
    mode           TEXT    NOT NULL,
    status         TEXT    NOT NULL,
    error          TEXT    NOT NULL DEFAULT '',
    operation_id   TEXT    NOT NULL DEFAULT '',
    size           INTEGER NOT NULL DEFAULT 0,
    consistency    TEXT    NOT NULL DEFAULT '',
    warnings       TEXT    NOT NULL DEFAULT '[]',
    created_at     INTEGER NOT NULL,
    finished_at    INTEGER,
    expires_at     INTEGER,
    verified_at    INTEGER
) STRICT;

CREATE INDEX backups_by_instance ON backups (instance_id, created_at);
