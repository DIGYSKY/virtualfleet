-- The AI agents (ADR-0069): their tokens do less than their role says, and ask a
-- person for the rest (ADR-0071).
ALTER TABLE tokens ADD COLUMN agent INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tokens ADD COLUMN asks_to_deploy INTEGER NOT NULL DEFAULT 0;

-- What an agent asked for. The request is sealed: an environment variable in it may
-- be a secret. It goes away with the token: the audit log remembers.
CREATE TABLE approvals (
    id          TEXT    PRIMARY KEY,
    token_id    TEXT    NOT NULL REFERENCES tokens (id) ON DELETE CASCADE,
    agent       TEXT    NOT NULL,
    action      TEXT    NOT NULL,
    target      TEXT    NOT NULL,
    request     TEXT    NOT NULL,
    status      TEXT    NOT NULL,
    created_at  INTEGER NOT NULL,
    expires_at  INTEGER NOT NULL,
    decided_at  INTEGER,
    actor_kind  TEXT    NOT NULL DEFAULT '', -- of who decided
    actor       TEXT    NOT NULL DEFAULT '',
    reason      TEXT    NOT NULL DEFAULT '',
    operation   TEXT    NOT NULL DEFAULT '',
    error       TEXT    NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX approvals_by_token ON approvals (token_id);
