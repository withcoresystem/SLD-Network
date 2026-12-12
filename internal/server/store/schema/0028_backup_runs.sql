PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS backup_runs (
    id               TEXT PRIMARY KEY,
    file_name        TEXT NOT NULL,
    destination_type TEXT NOT NULL,
    destination_path TEXT NOT NULL,
    bytes            INTEGER NOT NULL DEFAULT 0,
    status           TEXT NOT NULL DEFAULT 'running',
    error            TEXT,
    created_by       TEXT,
    created_at       TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_backup_runs_created ON backup_runs(created_at DESC);
