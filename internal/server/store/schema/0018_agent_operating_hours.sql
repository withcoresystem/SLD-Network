PRAGMA foreign_keys = ON;

ALTER TABLE agents ADD COLUMN operating_start TEXT NOT NULL DEFAULT '';
ALTER TABLE agents ADD COLUMN operating_end TEXT NOT NULL DEFAULT '';
ALTER TABLE agents ADD COLUMN operating_days TEXT NOT NULL DEFAULT '';
ALTER TABLE agents ADD COLUMN offline_alerts INTEGER NOT NULL DEFAULT 1;
ALTER TABLE agents ADD COLUMN last_offline_alert_at TEXT;
