PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS notification_profiles (
    id               TEXT PRIMARY KEY,
    name             TEXT NOT NULL,
    enabled          INTEGER NOT NULL DEFAULT 1,
    recipients       TEXT NOT NULL DEFAULT '',
    events_json      TEXT NOT NULL DEFAULT '[]',
    subject_template TEXT NOT NULL DEFAULT '',
    body_template    TEXT NOT NULL DEFAULT '',
    created_by       TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_notification_profiles_name ON notification_profiles(name COLLATE NOCASE);

ALTER TABLE notification_outbox ADD COLUMN profile_id TEXT REFERENCES notification_profiles(id) ON DELETE SET NULL;

ALTER TABLE notification_outbox ADD COLUMN recipients TEXT NOT NULL DEFAULT '';
