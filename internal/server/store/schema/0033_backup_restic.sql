PRAGMA foreign_keys = ON;

ALTER TABLE backup_runs ADD COLUMN engine TEXT NOT NULL DEFAULT 'builtin';
ALTER TABLE backup_runs ADD COLUMN snapshot_id TEXT;
ALTER TABLE backup_runs ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0;
