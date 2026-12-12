PRAGMA foreign_keys = ON;

ALTER TABLE notification_settings ADD COLUMN webhook_auth TEXT NOT NULL DEFAULT 'none';
ALTER TABLE notification_settings ADD COLUMN webhook_username TEXT NOT NULL DEFAULT '';
ALTER TABLE notification_settings ADD COLUMN webhook_secret_cipher TEXT;
ALTER TABLE notification_settings ADD COLUMN webhook_api_key_header TEXT NOT NULL DEFAULT 'X-API-Key';
