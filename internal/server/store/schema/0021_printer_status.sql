PRAGMA foreign_keys = ON;

ALTER TABLE printers ADD COLUMN last_check_at TEXT;
ALTER TABLE printers ADD COLUMN last_check_status TEXT NOT NULL DEFAULT 'unknown';
ALTER TABLE printers ADD COLUMN last_check_error TEXT;
ALTER TABLE printers ADD COLUMN last_offline_alert_at TEXT;
