-- The secrets that the instances and the apps of a group share (ADR-0042). The
-- value is encrypted, and tied to the group and the name.
CREATE TABLE shared_secrets (
    group_name  TEXT    NOT NULL REFERENCES instance_groups (name),
    name        TEXT    NOT NULL,
    description TEXT    NOT NULL DEFAULT '',
    value       TEXT    NOT NULL,
    created_at  INTEGER NOT NULL,
    changed_at  INTEGER NOT NULL,
    PRIMARY KEY (group_name, name)
) STRICT;
