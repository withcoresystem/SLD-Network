PRAGMA foreign_keys = ON;

ALTER TABLE notification_settings ADD COLUMN webhook_hmac_cipher TEXT;
ALTER TABLE notification_settings ADD COLUMN webhook_hmac_header TEXT NOT NULL DEFAULT 'X-SLD-Signature';
