-- The snapshots of the VMs (ADR-0036). libvirt has their disks, and this table what
-- it does not know: their names, and the settings of the VM at that time, encrypted.
CREATE TABLE snapshots (
    id          TEXT    PRIMARY KEY,
    instance_id TEXT    NOT NULL REFERENCES instances (id) ON DELETE CASCADE,
    name        TEXT    NOT NULL,
    spec        TEXT    NOT NULL,
    auto        INTEGER NOT NULL,
    created_at  INTEGER NOT NULL,
    expires_at  INTEGER,
    UNIQUE (instance_id, name)
) STRICT;
