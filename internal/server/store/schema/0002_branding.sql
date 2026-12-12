PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS sites (
    id     TEXT PRIMARY KEY,
    code   TEXT NOT NULL UNIQUE,
    name   TEXT NOT NULL,
    active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1))
);

CREATE TABLE IF NOT EXISTS assets (
    id         TEXT PRIMARY KEY,
    sha256     TEXT NOT NULL UNIQUE,
    kind       TEXT NOT NULL,
    mime       TEXT NOT NULL,
    size_bytes INTEGER NOT NULL,
    path       TEXT NOT NULL,
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_assets_kind ON assets(kind);

CREATE TABLE IF NOT EXISTS branding (
    id               INTEGER PRIMARY KEY CHECK (id = 1),
    display_name     TEXT NOT NULL,
    legal_name       TEXT NOT NULL DEFAULT '',
    logo_asset_id    TEXT REFERENCES assets(id) ON DELETE SET NULL,
    favicon_asset_id TEXT REFERENCES assets(id) ON DELETE SET NULL,
    primary_color    TEXT NOT NULL DEFAULT '#0f766e',
    accent_color     TEXT NOT NULL DEFAULT '#14b8a6',
    login_message    TEXT NOT NULL DEFAULT '',
    support_email    TEXT NOT NULL DEFAULT '',
    updated_by       TEXT REFERENCES users(id) ON DELETE SET NULL,
    updated_at       TEXT NOT NULL
);

INSERT OR IGNORE INTO branding (
    id, display_name, legal_name, primary_color, accent_color, login_message, support_email, updated_at
) VALUES (
    1, 'SLD-Network', 'Simple Label Designer', '#0f766e', '#14b8a6', '', '', strftime('%Y-%m-%dT%H:%M:%fZ','now')
);

CREATE TABLE IF NOT EXISTS settings (
    key        TEXT PRIMARY KEY,
    value_json TEXT NOT NULL CHECK (json_valid(value_json)),
    updated_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    updated_at TEXT NOT NULL
);
