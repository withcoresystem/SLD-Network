PRAGMA foreign_keys = ON;

ALTER TABLE printers ADD COLUMN operating_start TEXT NOT NULL DEFAULT '';
ALTER TABLE printers ADD COLUMN operating_end TEXT NOT NULL DEFAULT '';
ALTER TABLE printers ADD COLUMN operating_days TEXT NOT NULL DEFAULT '';
ALTER TABLE printers ADD COLUMN failure_alerts INTEGER NOT NULL DEFAULT 1;
