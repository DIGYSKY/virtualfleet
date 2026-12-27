-- The groups of instances, and the rules that they bring (ADR-0039). The name
-- never changes: the instances, the projects and the networks have it.
CREATE TABLE instance_groups (
    name        TEXT    PRIMARY KEY,
    description TEXT    NOT NULL DEFAULT '',
    config      TEXT    NOT NULL DEFAULT '{}',
    created_at  INTEGER NOT NULL
) STRICT;

INSERT INTO instance_groups (name, created_at)
    SELECT name, unixepoch() * 1000 FROM (
        SELECT 'default' AS name UNION SELECT group_name FROM instances UNION SELECT previous_group FROM instances UNION SELECT name FROM projects
    ) WHERE name IS NOT NULL AND name <> '';

-- The group that a network was made for, if any.
ALTER TABLE networks ADD COLUMN group_name TEXT NOT NULL DEFAULT '';
