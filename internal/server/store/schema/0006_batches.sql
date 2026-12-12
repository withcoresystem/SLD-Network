PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS print_batches (
    id                TEXT PRIMARY KEY,
    name              TEXT NOT NULL,
    template_id       TEXT NOT NULL REFERENCES templates(id) ON DELETE RESTRICT,
    template_version  INTEGER NOT NULL DEFAULT 0,
    printer_id        TEXT NOT NULL REFERENCES printers(id) ON DELETE RESTRICT,
    copies            INTEGER NOT NULL DEFAULT 1,
    status            TEXT NOT NULL DEFAULT 'queued',
    total             INTEGER NOT NULL,
    completed         INTEGER NOT NULL DEFAULT 0,
    failed            INTEGER NOT NULL DEFAULT 0,
    cancelled         INTEGER NOT NULL DEFAULT 0,
    dataset_path      TEXT NOT NULL,
    dataset_name      TEXT NOT NULL,
    error             TEXT,
    created_by        TEXT,
    created_at        TEXT NOT NULL,
    started_at        TEXT,
    finished_at       TEXT
);

CREATE INDEX IF NOT EXISTS idx_print_batches_created ON print_batches(created_at DESC);

ALTER TABLE print_jobs ADD COLUMN batch_id TEXT;
ALTER TABLE print_jobs ADD COLUMN row_index INTEGER NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_print_jobs_batch ON print_jobs(batch_id, row_index);
