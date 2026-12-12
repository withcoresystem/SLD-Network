PRAGMA foreign_keys = ON;

ALTER TABLE agents ADD COLUMN folder_id TEXT REFERENCES template_folders(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_agents_folder ON agents(folder_id);
