PRAGMA foreign_keys = ON;

ALTER TABLE connectors ADD COLUMN field_map_json TEXT NOT NULL DEFAULT '{}';
ALTER TABLE connectors ADD COLUMN schema_drift INTEGER NOT NULL DEFAULT 0;
