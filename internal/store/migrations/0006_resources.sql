-- The networks and the storage pools that Amiral made. The identifier is also on
-- the resource itself: both must agree before anything is deleted (ADR-0008).
CREATE TABLE networks (
    id         TEXT    PRIMARY KEY,
    kind       TEXT    NOT NULL CHECK (kind IN ('vm', 'ctr')),
    name       TEXT    NOT NULL,
    spec       TEXT    NOT NULL,
    created_at INTEGER NOT NULL,
    UNIQUE (kind, name)
) STRICT;

CREATE TABLE pools (
    id         TEXT    PRIMARY KEY,
    name       TEXT    NOT NULL UNIQUE,
    path       TEXT    NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;

-- A volume can outlive its instance. Its marker only proves something as long as
-- the state remembers whose it is, and old operations are forgotten.
CREATE TABLE former_instances (
    id         TEXT    PRIMARY KEY,
    kind       TEXT    NOT NULL,
    name       TEXT    NOT NULL,
    group_name TEXT    NOT NULL
) STRICT;

INSERT OR IGNORE INTO former_instances (id, kind, name, group_name)
    SELECT instance_id, kind, instance_name, '' FROM operations
    WHERE instance_id NOT IN (SELECT id FROM instances) ORDER BY seq DESC;

CREATE TRIGGER remember_instance AFTER DELETE ON instances BEGIN
    INSERT OR REPLACE INTO former_instances (id, kind, name, group_name) VALUES (old.id, old.kind, old.name, old.group_name);
END;
