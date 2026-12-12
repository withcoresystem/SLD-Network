PRAGMA foreign_keys = ON;

ALTER TABLE sessions ADD COLUMN last_seen_at TEXT;
ALTER TABLE sessions ADD COLUMN absolute_expires_at TEXT;

UPDATE sessions SET last_seen_at = created_at WHERE last_seen_at IS NULL;
UPDATE sessions SET absolute_expires_at = expires_at WHERE absolute_expires_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_sessions_absolute ON sessions(absolute_expires_at);
