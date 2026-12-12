PRAGMA foreign_keys = ON;

ALTER TABLE notification_settings ADD COLUMN smtp_host TEXT NOT NULL DEFAULT '';
ALTER TABLE notification_settings ADD COLUMN smtp_port INTEGER NOT NULL DEFAULT 587;
ALTER TABLE notification_settings ADD COLUMN smtp_username TEXT NOT NULL DEFAULT '';
ALTER TABLE notification_settings ADD COLUMN smtp_auth TEXT NOT NULL DEFAULT 'password';
ALTER TABLE notification_settings ADD COLUMN smtp_tls TEXT NOT NULL DEFAULT 'starttls';
ALTER TABLE notification_settings ADD COLUMN smtp_password_cipher TEXT;
ALTER TABLE notification_settings ADD COLUMN oauth_provider TEXT NOT NULL DEFAULT '';
ALTER TABLE notification_settings ADD COLUMN oauth_client_id TEXT NOT NULL DEFAULT '';
ALTER TABLE notification_settings ADD COLUMN oauth_tenant TEXT NOT NULL DEFAULT '';
ALTER TABLE notification_settings ADD COLUMN oauth_token_url TEXT NOT NULL DEFAULT '';
ALTER TABLE notification_settings ADD COLUMN oauth_scope TEXT NOT NULL DEFAULT '';
ALTER TABLE notification_settings ADD COLUMN oauth_client_secret_cipher TEXT;
ALTER TABLE notification_settings ADD COLUMN oauth_refresh_token_cipher TEXT;
