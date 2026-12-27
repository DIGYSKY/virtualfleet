-- What an instance had before the operation that is changing it. It gets it back
-- if the operation fails.
ALTER TABLE instances ADD COLUMN previous_spec TEXT;
ALTER TABLE instances ADD COLUMN previous_group TEXT;
