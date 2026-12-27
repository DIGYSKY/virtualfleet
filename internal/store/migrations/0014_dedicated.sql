-- The VM where a project keeps everything that it runs (ADR-0031).
ALTER TABLE projects ADD COLUMN vm_id TEXT NOT NULL DEFAULT '';
