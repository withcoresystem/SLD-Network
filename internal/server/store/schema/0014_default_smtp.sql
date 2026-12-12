PRAGMA foreign_keys = ON;

UPDATE notification_settings
SET provider = 'smtp',
    smtp_port = 587,
    smtp_auth = 'password',
    smtp_tls = 'starttls'
WHERE id = 1
  AND provider = 'resend'
  AND COALESCE(api_key_cipher, '') = ''
  AND COALESCE(smtp_host, '') = '';
