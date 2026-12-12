PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS roles (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    built_in    INTEGER NOT NULL DEFAULT 1 CHECK (built_in IN (0, 1)),
    created_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS permissions (
    id          TEXT PRIMARY KEY,
    description TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS role_permissions (
    role_id       TEXT NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_id TEXT NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

CREATE TABLE IF NOT EXISTS users (
    id            TEXT PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE,
    display_name  TEXT NOT NULL DEFAULT '',
    email         TEXT,
    password_hash TEXT NOT NULL,
    active        INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL,
    last_login_at TEXT
);

CREATE TABLE IF NOT EXISTS user_roles (
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id     TEXT NOT NULL REFERENCES roles(id) ON DELETE RESTRICT,
    is_primary  INTEGER NOT NULL DEFAULT 0 CHECK (is_primary IN (0, 1)),
    assigned_at TEXT NOT NULL,
    assigned_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    PRIMARY KEY (user_id, role_id)
);

CREATE UNIQUE INDEX IF NOT EXISTS user_roles_primary
    ON user_roles(user_id) WHERE is_primary = 1;

CREATE TABLE IF NOT EXISTS user_scopes (
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    scope_type TEXT NOT NULL CHECK (scope_type IN ('global', 'site', 'printer_group', 'template_folder')),
    scope_id   TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (user_id, scope_type, scope_id)
);

CREATE TABLE IF NOT EXISTS sessions (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    csrf       TEXT NOT NULL,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    ip         TEXT,
    user_agent TEXT
);

CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS api_tokens (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    user_id      TEXT REFERENCES users(id) ON DELETE CASCADE,
    scope_type   TEXT NOT NULL DEFAULT 'global' CHECK (scope_type IN ('global', 'site', 'printer_group')),
    scope_id     TEXT NOT NULL DEFAULT '',
    active       INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    created_at   TEXT NOT NULL,
    expires_at   TEXT,
    last_used_at TEXT
);

CREATE TABLE IF NOT EXISTS audit_segments (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    segment_key    TEXT NOT NULL UNIQUE,
    started_at     TEXT NOT NULL,
    ended_at       TEXT,
    first_seq      INTEGER NOT NULL DEFAULT 1,
    last_seq       INTEGER NOT NULL DEFAULT 0,
    prev_root_hash TEXT NOT NULL DEFAULT '',
    root_hash      TEXT NOT NULL DEFAULT '',
    event_count    INTEGER NOT NULL DEFAULT 0,
    exported_at    TEXT
);

CREATE TABLE IF NOT EXISTS audit_events (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    event_id         TEXT NOT NULL UNIQUE,
    segment_id       INTEGER NOT NULL REFERENCES audit_segments(id) ON DELETE RESTRICT,
    event_seq        INTEGER NOT NULL,
    schema_version   INTEGER NOT NULL DEFAULT 1,
    occurred_at      TEXT NOT NULL,
    recorded_at      TEXT NOT NULL,
    actor_type       TEXT NOT NULL,
    actor_id         TEXT,
    action           TEXT NOT NULL,
    resource_type    TEXT NOT NULL,
    resource_id      TEXT,
    outcome          TEXT NOT NULL,
    severity         TEXT NOT NULL,
    request_id       TEXT,
    trace_id         TEXT,
    job_id           TEXT,
    agent_id         TEXT,
    printer_id       TEXT,
    template_id      TEXT,
    template_version INTEGER,
    protocol_pack_id TEXT,
    source_ip        TEXT,
    before_hash      TEXT,
    after_hash       TEXT,
    reason           TEXT,
    metadata_json    TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(metadata_json)),
    prev_hash        TEXT NOT NULL,
    event_hash       TEXT NOT NULL,
    UNIQUE (segment_id, event_seq)
);

CREATE INDEX IF NOT EXISTS idx_audit_created ON audit_events(occurred_at);
CREATE INDEX IF NOT EXISTS idx_audit_actor ON audit_events(actor_id, occurred_at);
CREATE INDEX IF NOT EXISTS idx_audit_action ON audit_events(action, occurred_at);
CREATE INDEX IF NOT EXISTS idx_audit_job ON audit_events(job_id);
