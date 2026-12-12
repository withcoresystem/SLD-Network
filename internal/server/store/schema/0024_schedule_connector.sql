PRAGMA foreign_keys = ON;

ALTER TABLE print_schedules ADD COLUMN connector_id TEXT NOT NULL DEFAULT '';
ALTER TABLE print_schedules ADD COLUMN query_text TEXT NOT NULL DEFAULT '';
ALTER TABLE print_schedules ADD COLUMN params_json TEXT NOT NULL DEFAULT '{}';
ALTER TABLE print_schedules ADD COLUMN row_limit INTEGER NOT NULL DEFAULT 100;

CREATE INDEX IF NOT EXISTS idx_print_schedules_connector ON print_schedules(connector_id);
