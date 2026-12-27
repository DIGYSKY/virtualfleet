-- What the user chose, as JSON. What is missing has its default value.
CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
) STRICT;

-- The alerts that have not ended.
CREATE TABLE alerts (
    subject TEXT    PRIMARY KEY, -- what is wrong, with what
    id      TEXT    NOT NULL UNIQUE,
    data    TEXT    NOT NULL,
    since   INTEGER NOT NULL,
    seen_at INTEGER
) STRICT;
