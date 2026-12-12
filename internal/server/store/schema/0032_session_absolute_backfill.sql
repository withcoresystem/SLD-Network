PRAGMA foreign_keys = ON;

-- Sessions created before idle-timeout support stored the original expiry in
-- both columns. Give them the normal 8-hour absolute window from creation so
-- activity can still extend the idle deadline. Sessions configured with an
-- idle timeout of 8 hours or more already have a longer absolute deadline and
-- are left untouched.
UPDATE sessions
SET absolute_expires_at = strftime(
    '%Y-%m-%dT%H:%M:%fZ', substr(created_at, 1, 19), '+8 hours'
)
WHERE absolute_expires_at = expires_at
  AND expires_at < strftime(
    '%Y-%m-%dT%H:%M:%fZ', substr(created_at, 1, 19), '+8 hours'
  );
