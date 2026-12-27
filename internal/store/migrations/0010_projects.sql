-- What Amiral deploys from Git repositories (ADR-0025).
CREATE TABLE projects (
    id          TEXT    PRIMARY KEY,
    name        TEXT    NOT NULL UNIQUE, -- also the group of its instances
    description TEXT    NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL
) STRICT;

CREATE TABLE apps (
    id          TEXT    PRIMARY KEY,
    project_id  TEXT    NOT NULL REFERENCES projects (id),
    name        TEXT    NOT NULL UNIQUE,
    config      TEXT    NOT NULL, -- encrypted
    -- No foreign key: the instance may be deleted, and made again.
    instance_id TEXT    NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL
) STRICT;

CREATE TABLE releases (
    id             TEXT    PRIMARY KEY,
    app_id         TEXT    NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    number         INTEGER NOT NULL,
    status         TEXT    NOT NULL CHECK (status IN ('waiting', 'building', 'deploying', 'live', 'previous', 'failed', 'skipped', 'canceled')),
    branch         TEXT    NOT NULL DEFAULT '',
    commit_hash    TEXT    NOT NULL DEFAULT '',
    commit_message TEXT    NOT NULL DEFAULT '',
    commit_author  TEXT    NOT NULL DEFAULT '',
    commit_at      INTEGER,
    restores       INTEGER NOT NULL DEFAULT 0, -- the number of the release that it puts back
    image          TEXT    NOT NULL DEFAULT '', -- empty once it is deleted
    operation      TEXT    NOT NULL DEFAULT '',
    error          TEXT    NOT NULL DEFAULT '',
    actor_kind     TEXT    NOT NULL,
    actor          TEXT    NOT NULL,
    created_at     INTEGER NOT NULL,
    started_at     INTEGER,
    finished_at    INTEGER,
    UNIQUE (app_id, number)
) STRICT;

-- One version of an app is online, and one at most is on its way.
CREATE UNIQUE INDEX releases_live ON releases (app_id) WHERE status = 'live';
CREATE UNIQUE INDEX releases_doing ON releases (app_id) WHERE status IN ('building', 'deploying');
CREATE UNIQUE INDEX releases_waiting ON releases (app_id) WHERE status = 'waiting';
