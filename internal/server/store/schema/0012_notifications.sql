PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS notification_settings (
    id                    INTEGER PRIMARY KEY CHECK (id = 1),
    enabled               INTEGER NOT NULL DEFAULT 0,
    provider              TEXT NOT NULL DEFAULT 'resend',
    from_address          TEXT NOT NULL DEFAULT '',
    recipients            TEXT NOT NULL DEFAULT '',
    api_key_cipher        TEXT,
    webhook_url           TEXT NOT NULL DEFAULT '',
    notify_health_failed  INTEGER NOT NULL DEFAULT 1,
    notify_drift          INTEGER NOT NULL DEFAULT 1,
    notify_recovered      INTEGER NOT NULL DEFAULT 1,
    updated_by            TEXT,
    updated_at            TEXT NOT NULL
);

INSERT OR IGNORE INTO notification_settings(id, enabled, provider, updated_at)
VALUES (1, 0, 'resend', '1970-01-01T00:00:00Z');

CREATE TABLE IF NOT EXISTS notification_outbox (
    id              TEXT PRIMARY KEY,
    event           TEXT NOT NULL,
    provider        TEXT NOT NULL,
    subject         TEXT NOT NULL,
    body            TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'pending',
    attempts        INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TEXT,
    last_error      TEXT,
    created_at      TEXT NOT NULL,
    sent_at         TEXT
);

CREATE INDEX IF NOT EXISTS idx_notification_outbox_due ON notification_outbox(status, next_attempt_at);
