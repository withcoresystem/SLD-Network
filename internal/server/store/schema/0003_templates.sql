PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS template_folders (
    id         TEXT PRIMARY KEY,
    parent_id  TEXT REFERENCES template_folders(id) ON DELETE RESTRICT,
    site_id    TEXT REFERENCES sites(id) ON DELETE SET NULL,
    name       TEXT NOT NULL,
    slug       TEXT NOT NULL,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at TEXT NOT NULL,
    UNIQUE (parent_id, slug)
);

CREATE INDEX IF NOT EXISTS idx_template_folders_parent ON template_folders(parent_id);

CREATE TABLE IF NOT EXISTS templates (
    id                 TEXT PRIMARY KEY,
    name               TEXT NOT NULL,
    description        TEXT NOT NULL DEFAULT '',
    folder_id          TEXT REFERENCES template_folders(id) ON DELETE SET NULL,
    site_id            TEXT REFERENCES sites(id) ON DELETE SET NULL,
    status             TEXT NOT NULL DEFAULT 'draft'
                       CHECK (status IN ('draft', 'published', 'archived')),
    owner_id           TEXT REFERENCES users(id) ON DELETE SET NULL,
    latest_version     INTEGER NOT NULL DEFAULT 0,
    thumbnail_asset_id TEXT REFERENCES assets(id) ON DELETE SET NULL,
    created_at         TEXT NOT NULL,
    updated_at         TEXT NOT NULL,
    last_used_at       TEXT
);

CREATE INDEX IF NOT EXISTS idx_templates_folder ON templates(folder_id, status, updated_at);
CREATE INDEX IF NOT EXISTS idx_templates_status ON templates(status, updated_at);
CREATE INDEX IF NOT EXISTS idx_templates_owner ON templates(owner_id);

CREATE TABLE IF NOT EXISTS template_versions (
    id             TEXT PRIMARY KEY,
    template_id    TEXT NOT NULL REFERENCES templates(id) ON DELETE RESTRICT,
    version        INTEGER NOT NULL,
    schema_version INTEGER NOT NULL DEFAULT 2,
    content_json   TEXT NOT NULL CHECK (json_valid(content_json)),
    content_hash   TEXT NOT NULL,
    changelog      TEXT NOT NULL DEFAULT '',
    created_by     TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at     TEXT NOT NULL,
    published_by   TEXT REFERENCES users(id) ON DELETE SET NULL,
    published_at   TEXT NOT NULL,
    UNIQUE (template_id, version)
);

CREATE INDEX IF NOT EXISTS idx_template_versions_template ON template_versions(template_id, version DESC);

CREATE TABLE IF NOT EXISTS template_drafts (
    template_id  TEXT PRIMARY KEY REFERENCES templates(id) ON DELETE CASCADE,
    base_version INTEGER NOT NULL DEFAULT 0,
    revision     INTEGER NOT NULL DEFAULT 1,
    content_json TEXT NOT NULL CHECK (json_valid(content_json)),
    updated_by   TEXT REFERENCES users(id) ON DELETE SET NULL,
    updated_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS template_tags (
    id   TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE
);

CREATE TABLE IF NOT EXISTS template_tag_map (
    template_id TEXT NOT NULL REFERENCES templates(id) ON DELETE CASCADE,
    tag_id      TEXT NOT NULL REFERENCES template_tags(id) ON DELETE CASCADE,
    PRIMARY KEY (template_id, tag_id)
);

CREATE TABLE IF NOT EXISTS template_favorites (
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    template_id TEXT NOT NULL REFERENCES templates(id) ON DELETE CASCADE,
    created_at  TEXT NOT NULL,
    PRIMARY KEY (user_id, template_id)
);

CREATE TABLE IF NOT EXISTS template_recent (
    user_id        TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    template_id    TEXT NOT NULL REFERENCES templates(id) ON DELETE CASCADE,
    last_opened_at TEXT NOT NULL,
    open_count     INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (user_id, template_id)
);

CREATE TABLE IF NOT EXISTS template_assets (
    template_id TEXT NOT NULL REFERENCES templates(id) ON DELETE CASCADE,
    asset_id    TEXT NOT NULL REFERENCES assets(id) ON DELETE RESTRICT,
    role        TEXT NOT NULL DEFAULT 'asset',
    PRIMARY KEY (template_id, asset_id)
);

CREATE VIRTUAL TABLE IF NOT EXISTS template_search USING fts5(
    template_id UNINDEXED,
    name,
    description,
    tags,
    tokenize = 'unicode61'
);
