-- What a restart of Amiral must not lose (ticket 225).
CREATE TABLE sessions (
    hash       TEXT    PRIMARY KEY, -- of the content of the cookie, which is not kept
    account_id TEXT    REFERENCES accounts(id) ON DELETE CASCADE, -- none: opened with the administration token
    epoch      INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
) STRICT;

CREATE TABLE events (
    id       INTEGER PRIMARY KEY,
    at       INTEGER NOT NULL,
    kind     TEXT    NOT NULL,
    instance TEXT    NOT NULL,
    action   TEXT    NOT NULL
) STRICT;
