-- Where the alerts are told (ADR-0037). The address is encrypted: it is enough to
-- write there.
CREATE TABLE channels (
    id            TEXT    PRIMARY KEY,
    name          TEXT    NOT NULL UNIQUE,
    config        TEXT    NOT NULL,
    created_at    INTEGER NOT NULL,
    sent_at       INTEGER, -- the last message that went through
    attempts      INTEGER NOT NULL DEFAULT 0, -- that failed since
    next_at       INTEGER,
    error         TEXT    NOT NULL DEFAULT '',
    failing_since INTEGER
) STRICT;

-- What waits to be sent. It is written with the alert, in the same transaction.
CREATE TABLE notices (
    id         INTEGER PRIMARY KEY,
    channel_id TEXT    NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    alert_id   TEXT    NOT NULL,
    ended      INTEGER NOT NULL,
    since      INTEGER NOT NULL,
    data       TEXT    NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;

CREATE INDEX notices_by_channel ON notices (channel_id, id);
