PRAGMA foreign_keys = ON;

-- Backup is now Restic-only. Existing built-in settings are no longer used.
-- Disable scheduled backup until an administrator completes the Restic wizard.
UPDATE system_settings SET value = 'false' WHERE key = 'backup.enabled';

DELETE FROM system_settings WHERE key IN (
    'backup.destination_type',
    'backup.path',
    'backup.host',
    'backup.username',
    'backup.password',
    'backup.host_key',
    'backup.tls_skip_verify',
    'backup.format',
    'backup.passphrase',
    'backup.engine'
);
