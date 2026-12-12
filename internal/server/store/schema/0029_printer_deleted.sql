PRAGMA foreign_keys = ON;

ALTER TABLE printers ADD COLUMN deleted_at TEXT;

CREATE INDEX IF NOT EXISTS idx_printers_deleted ON printers(deleted_at);
