PRAGMA foreign_keys = ON;

ALTER TABLE printers ADD COLUMN folder_id TEXT REFERENCES template_folders(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_printers_folder ON printers(folder_id);
