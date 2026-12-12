PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS agents (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    site_id       TEXT,
    platform      TEXT NOT NULL DEFAULT '',
    hostname      TEXT NOT NULL DEFAULT '',
    version       TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'enrolled',
    token_hash    TEXT NOT NULL UNIQUE,
    token_prefix  TEXT NOT NULL,
    last_seen_at  TEXT,
    created_by    TEXT,
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL,
    revoked_at    TEXT
);

CREATE INDEX IF NOT EXISTS idx_agents_status ON agents(status, name);

ALTER TABLE printers ADD COLUMN agent_id TEXT;
ALTER TABLE print_jobs ADD COLUMN agent_id TEXT;
ALTER TABLE print_jobs ADD COLUMN lease_until TEXT;

CREATE INDEX IF NOT EXISTS idx_print_jobs_agent ON print_jobs(agent_id, status, created_at);
CREATE INDEX IF NOT EXISTS idx_printers_agent ON printers(agent_id);
