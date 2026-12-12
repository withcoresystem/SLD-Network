PRAGMA foreign_keys = ON;

ALTER TABLE printers ADD COLUMN retry_limit INTEGER NOT NULL DEFAULT 2;
ALTER TABLE printers ADD COLUMN retry_delay_seconds INTEGER NOT NULL DEFAULT 30;

ALTER TABLE print_jobs ADD COLUMN attempts INTEGER NOT NULL DEFAULT 0;
ALTER TABLE print_jobs ADD COLUMN next_attempt_at TEXT;
ALTER TABLE print_jobs ADD COLUMN reprint_of TEXT;
