-- An agent that also waits for a person before it starts, stops or restarts (ADR-0069).
ALTER TABLE tokens ADD COLUMN asks_to_operate INTEGER NOT NULL DEFAULT 0;
