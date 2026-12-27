-- What the builds of each app left on the engines, to delete with the app (ADR-0025).
-- No foreign key: a step stays here until its engine deleted it.
CREATE TABLE build_cache (
    engine  TEXT    NOT NULL, -- the VM, or nothing for the node
    step    TEXT    NOT NULL,
    app_id  TEXT    NOT NULL,
    used_at INTEGER NOT NULL, -- by the clock of the engine
    PRIMARY KEY (engine, step, app_id)
) STRICT;
