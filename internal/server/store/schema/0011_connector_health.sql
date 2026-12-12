PRAGMA foreign_keys = ON;

ALTER TABLE connectors ADD COLUMN last_health_at TEXT;
ALTER TABLE connectors ADD COLUMN health_status TEXT NOT NULL DEFAULT 'unknown';
ALTER TABLE connectors ADD COLUMN health_error TEXT;
ALTER TABLE connectors ADD COLUMN health_fail_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE connectors ADD COLUMN drift_detected_at TEXT;
