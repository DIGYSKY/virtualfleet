-- An instance can run inside another one, such as a container in a VM. Its name
-- starts with the one of its parent, which makes it unique there only (EF-134).
-- It goes away with its parent.
ALTER TABLE instances ADD COLUMN parent_id TEXT REFERENCES instances (id) ON DELETE CASCADE;

CREATE INDEX instances_inside ON instances (parent_id);
