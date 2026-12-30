-- What became of the export that an instance makes just before a backup (ADR-0065).
ALTER TABLE backups ADD COLUMN export TEXT NOT NULL DEFAULT ''; -- in JSON, empty without one
