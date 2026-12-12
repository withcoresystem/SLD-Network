PRAGMA foreign_keys = ON;

ALTER TABLE agents ADD COLUMN heartbeat_seconds INTEGER NOT NULL DEFAULT 15;
