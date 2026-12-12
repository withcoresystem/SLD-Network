PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS printers (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    site_id         TEXT,
    protocol        TEXT NOT NULL DEFAULT 'zpl',
    mode            TEXT NOT NULL DEFAULT 'native',
    address         TEXT NOT NULL,
    dpi             INTEGER NOT NULL DEFAULT 203,
    darkness        INTEGER NOT NULL DEFAULT 15,
    speed           INTEGER NOT NULL DEFAULT 4,
    gap_mm          REAL NOT NULL DEFAULT 2,
    offset_x_mm     REAL NOT NULL DEFAULT 0,
    offset_y_mm     REAL NOT NULL DEFAULT 0,
    media_type      TEXT NOT NULL DEFAULT 'gap',
    enabled         INTEGER NOT NULL DEFAULT 1,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_printers_name ON printers(name);

CREATE TABLE IF NOT EXISTS print_jobs (
    id               TEXT PRIMARY KEY,
    template_id      TEXT NOT NULL REFERENCES templates(id),
    template_version INTEGER NOT NULL,
    printer_id       TEXT NOT NULL REFERENCES printers(id),
    status           TEXT NOT NULL DEFAULT 'queued',
    copies           INTEGER NOT NULL DEFAULT 1,
    bytes            INTEGER NOT NULL DEFAULT 0,
    payload_sha256   TEXT,
    error            TEXT,
    requested_by     TEXT,
    created_at       TEXT NOT NULL,
    started_at       TEXT,
    completed_at     TEXT
);

CREATE INDEX IF NOT EXISTS idx_print_jobs_queue ON print_jobs(status, created_at);
CREATE INDEX IF NOT EXISTS idx_print_jobs_template ON print_jobs(template_id, created_at DESC);

CREATE TABLE IF NOT EXISTS print_job_events (
    id            TEXT PRIMARY KEY,
    job_id        TEXT NOT NULL REFERENCES print_jobs(id),
    status        TEXT NOT NULL,
    message       TEXT,
    actor_id      TEXT,
    metadata_json TEXT NOT NULL DEFAULT '{}',
    at            TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_print_job_events_job ON print_job_events(job_id, at);
