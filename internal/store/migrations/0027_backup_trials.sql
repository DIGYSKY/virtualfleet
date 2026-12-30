-- The last trial of a restore, for each instance of a schedule (ADR-0067). A row that runs
-- also names the copy, which must be deleted if the server stops. Backups come and go: the
-- row stays, since it tells when the next trial is due.
CREATE TABLE backup_trials (
    id          TEXT PRIMARY KEY, -- of the copy too
    schedule_id TEXT NOT NULL,
    instance_id TEXT NOT NULL,
    instance    TEXT NOT NULL,
    kind        TEXT NOT NULL,
    backup_id   TEXT NOT NULL,
    status      TEXT NOT NULL,
    error       TEXT NOT NULL DEFAULT '',
    notes       TEXT NOT NULL DEFAULT '[]', -- in JSON
    failure     TEXT NOT NULL DEFAULT '',   -- the last one, until a trial succeeds
    failed_at   INTEGER,
    started_at  INTEGER NOT NULL,
    finished_at INTEGER,
    UNIQUE (schedule_id, instance_id)
) STRICT;
