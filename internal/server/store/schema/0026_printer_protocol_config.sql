PRAGMA foreign_keys = ON;

ALTER TABLE printers ADD COLUMN protocol_config_json TEXT NOT NULL DEFAULT '{}';
