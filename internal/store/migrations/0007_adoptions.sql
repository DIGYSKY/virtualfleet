-- The instances that Amiral takes over. Until the last one works, what they were
-- stays aside to go back (ADR-0022).
CREATE TABLE adoptions (
    seq         INTEGER PRIMARY KEY AUTOINCREMENT,
    id          TEXT    NOT NULL UNIQUE,
    group_name  TEXT    NOT NULL,
    goal        TEXT    NOT NULL CHECK (goal IN ('adopt', 'undo')),
    actor_kind  TEXT    NOT NULL,
    actor       TEXT    NOT NULL,
    created_at  INTEGER NOT NULL,
    finished_at INTEGER
) STRICT;

-- No foreign key to the instance: going back forgets it.
CREATE TABLE adopted (
    adoption_id   TEXT    NOT NULL REFERENCES adoptions (id) ON DELETE CASCADE,
    position      INTEGER NOT NULL,
    instance_id   TEXT    NOT NULL,
    instance_name TEXT    NOT NULL,
    kind          TEXT    NOT NULL,
    origin        TEXT    NOT NULL,
    step          TEXT    NOT NULL DEFAULT '', -- the last action that succeeded
    failure       TEXT    NOT NULL DEFAULT '',
    PRIMARY KEY (adoption_id, position)
) STRICT;

CREATE INDEX adopted_by_instance ON adopted (instance_id);
