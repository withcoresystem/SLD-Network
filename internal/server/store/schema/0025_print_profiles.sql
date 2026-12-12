PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS print_profiles (
    id                TEXT PRIMARY KEY,
    name              TEXT NOT NULL,
    description       TEXT NOT NULL DEFAULT '',
    connector_id      TEXT NOT NULL REFERENCES connectors(id) ON DELETE RESTRICT,
    query_text        TEXT NOT NULL DEFAULT '',
    params_json       TEXT NOT NULL DEFAULT '{}',
    template_id       TEXT NOT NULL REFERENCES templates(id) ON DELETE RESTRICT,
    template_version  INTEGER NOT NULL DEFAULT 0,
    printer_id        TEXT NOT NULL REFERENCES printers(id) ON DELETE RESTRICT,
    copies            INTEGER NOT NULL DEFAULT 1,
    row_limit         INTEGER NOT NULL DEFAULT 100,
    mode              TEXT NOT NULL DEFAULT 'per_row',
    enabled           INTEGER NOT NULL DEFAULT 1,
    folder_id         TEXT,
    created_by        TEXT,
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_print_profiles_name ON print_profiles(name COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS idx_print_profiles_folder ON print_profiles(folder_id);

ALTER TABLE print_schedules ADD COLUMN profile_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_print_schedules_profile ON print_schedules(profile_id);
