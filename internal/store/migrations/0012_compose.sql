-- What the files of Compose need (ADR-0027).
ALTER TABLE projects ADD COLUMN rights TEXT NOT NULL DEFAULT ''; -- separated by commas
ALTER TABLE releases ADD COLUMN bundle TEXT NOT NULL DEFAULT ''; -- encrypted
ALTER TABLE releases ADD COLUMN missing TEXT NOT NULL DEFAULT ''; -- the rights that it lacks
ALTER TABLE networks ADD COLUMN app_id TEXT NOT NULL DEFAULT ''; -- goes away with it
