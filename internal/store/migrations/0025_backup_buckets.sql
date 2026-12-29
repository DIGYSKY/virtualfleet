-- A destination may be a bucket of an S3 storage, and a schedule may send its backups to
-- a second destination (ADR-0061).
ALTER TABLE backup_destinations ADD COLUMN config TEXT NOT NULL DEFAULT ''; -- encrypted: the bucket and its keys, empty for a directory
ALTER TABLE backup_schedules ADD COLUMN copy_to_id TEXT REFERENCES backup_destinations (id);
ALTER TABLE backups ADD COLUMN copy_of TEXT NOT NULL DEFAULT ''; -- the backup to copy, rather than to read the instance again
