PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS print_schedules (
    id                TEXT PRIMARY KEY,
    name              TEXT NOT NULL,
    template_id       TEXT NOT NULL REFERENCES templates(id) ON DELETE RESTRICT,
    template_version  INTEGER NOT NULL DEFAULT 0,
    printer_id        TEXT NOT NULL REFERENCES printers(id) ON DELETE RESTRICT,
    copies            INTEGER NOT NULL DEFAULT 1,
    schedule_type     TEXT NOT NULL,
    time_of_day       TEXT NOT NULL DEFAULT '',
    weekdays_json     TEXT NOT NULL DEFAULT '[]',
    interval_minutes  INTEGER NOT NULL DEFAULT 0,
    timezone          TEXT NOT NULL DEFAULT '',
    enabled           INTEGER NOT NULL DEFAULT 1,
    next_run_at       TEXT,
    last_run_at       TEXT,
    last_status       TEXT,
    last_error        TEXT,
    created_by        TEXT,
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_print_schedules_due ON print_schedules(enabled, next_run_at);
CREATE INDEX IF NOT EXISTS idx_print_schedules_template ON print_schedules(template_id);

ALTER TABLE print_jobs ADD COLUMN schedule_id TEXT;
ALTER TABLE print_jobs ADD COLUMN source TEXT NOT NULL DEFAULT 'manual';

CREATE INDEX IF NOT EXISTS idx_print_jobs_schedule ON print_jobs(schedule_id, created_at DESC);
