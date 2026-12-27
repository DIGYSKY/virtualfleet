-- Who may use this node (EF-90). A password is an Argon2id hash, a TOTP key is
-- sealed, and an invitation or a recovery code is only known by its SHA-256.
CREATE TABLE accounts (
    id            TEXT    PRIMARY KEY,
    name          TEXT    NOT NULL UNIQUE,
    role          TEXT    NOT NULL,
    password      TEXT    NOT NULL DEFAULT '', -- empty until the invitation is accepted
    totp_key      TEXT    NOT NULL DEFAULT '',
    totp_on       INTEGER NOT NULL DEFAULT 0,
    totp_step     INTEGER NOT NULL DEFAULT 0,  -- of the last code, which serves once
    invitation    TEXT    UNIQUE,
    invited_until INTEGER,
    epoch         INTEGER NOT NULL DEFAULT 1,  -- the sessions of an older one are closed
    created_at    INTEGER NOT NULL,
    last_login_at INTEGER
) STRICT;

CREATE TABLE recovery_codes (
    account_id TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    hash       TEXT NOT NULL,
    PRIMARY KEY (account_id, hash)
) STRICT;

-- The API tokens (EF-92). One without an owner was created on the node itself.
CREATE TABLE tokens (
    id           TEXT    PRIMARY KEY,
    name         TEXT    NOT NULL UNIQUE,
    role         TEXT    NOT NULL,
    hash         TEXT    NOT NULL UNIQUE,
    owner_id     TEXT    REFERENCES accounts (id) ON DELETE CASCADE,
    created_at   INTEGER NOT NULL,
    expires_at   INTEGER,
    last_used_at INTEGER
) STRICT;

-- Who did what (EF-93). Nothing here points to an account: the log outlives it.
CREATE TABLE audit (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    at         INTEGER NOT NULL,
    actor_kind TEXT    NOT NULL,
    actor      TEXT    NOT NULL,
    role       TEXT    NOT NULL,
    via        TEXT    NOT NULL,
    address    TEXT    NOT NULL,
    action     TEXT    NOT NULL,
    target     TEXT    NOT NULL,
    result     TEXT    NOT NULL,
    code       TEXT    NOT NULL,
    message    TEXT    NOT NULL,
    operation  TEXT    NOT NULL,
    details    TEXT    NOT NULL
) STRICT;

CREATE INDEX audit_by_actor ON audit (actor_kind, actor);
CREATE INDEX audit_by_time ON audit (at);

CREATE TRIGGER audit_is_final BEFORE UPDATE ON audit
BEGIN
    SELECT RAISE(ABORT, 'the audit log cannot be modified');
END;

-- How the operations of the log ended: they end after they are logged, and are
-- forgotten before.
CREATE TABLE audit_results (
    operation TEXT    PRIMARY KEY,
    at        INTEGER NOT NULL,
    failure   TEXT    NOT NULL -- empty when it went well
) STRICT;

ALTER TABLE operations ADD COLUMN actor_kind TEXT NOT NULL DEFAULT '';
ALTER TABLE operations ADD COLUMN actor TEXT NOT NULL DEFAULT '';
