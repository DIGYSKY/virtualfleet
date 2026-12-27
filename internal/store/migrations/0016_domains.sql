-- The domains whose records Amiral writes, and what it wrote (ADR-0033).
CREATE TABLE dns_accesses (
    id         TEXT    PRIMARY KEY,
    name       TEXT    NOT NULL UNIQUE,
    config     TEXT    NOT NULL, -- encrypted
    changed_at INTEGER NOT NULL
) STRICT;

CREATE TABLE domains (
    name      TEXT PRIMARY KEY,
    access_id TEXT NOT NULL REFERENCES dns_accesses (id),
    leads_to  TEXT NOT NULL -- a JSON list
) STRICT;

-- Those that someone asked for. Those of the entrypoints are not here.
CREATE TABLE subdomains (
    host     TEXT PRIMARY KEY,
    domain   TEXT NOT NULL REFERENCES domains (name),
    leads_to TEXT NOT NULL -- a JSON list, empty for that of the domain
) STRICT;

-- Every record that Amiral made. It never touches another one.
CREATE TABLE dns_records (
    id        INTEGER PRIMARY KEY,
    domain    TEXT NOT NULL REFERENCES domains (name),
    name      TEXT NOT NULL,
    type      TEXT NOT NULL,
    value     TEXT NOT NULL,
    remote_id TEXT NOT NULL DEFAULT '', -- empty until the provider has answered
    UNIQUE (domain, name, type, value)
) STRICT;
