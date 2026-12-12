PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS connectors (
    id                 TEXT PRIMARY KEY,
    name               TEXT NOT NULL,
    kind               TEXT NOT NULL,
    host               TEXT NOT NULL DEFAULT '',
    port               INTEGER NOT NULL DEFAULT 0,
    database_name      TEXT NOT NULL DEFAULT '',
    username           TEXT NOT NULL DEFAULT '',
    secret_cipher      TEXT,
    path               TEXT NOT NULL DEFAULT '',
    ssl_mode           TEXT NOT NULL DEFAULT '',
    options_json       TEXT NOT NULL DEFAULT '{}',
    query_text         TEXT NOT NULL DEFAULT '',
    query_limit        INTEGER NOT NULL DEFAULT 100,
    timeout_seconds    INTEGER NOT NULL DEFAULT 15,
    status             TEXT NOT NULL DEFAULT 'draft',
    last_test_at       TEXT,
    last_test_status   TEXT,
    last_test_error    TEXT,
    schema_fingerprint TEXT,
    created_by         TEXT,
    created_at         TEXT NOT NULL,
    updated_at         TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_connectors_name ON connectors(name COLLATE NOCASE);
