package store

import (
	"context"
	"database/sql"
	"time"
)

type Session struct {
	ID                string
	UserID            string
	CSRF              string
	CreatedAt         time.Time
	LastSeenAt        time.Time
	ExpiresAt         time.Time
	AbsoluteExpiresAt time.Time
}

func (s *Store) CreateSession(ctx context.Context, userID, tokenHash, csrf, ip, userAgent string, expires, absoluteExpires time.Time) error {
	now := Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sessions(id, user_id, csrf, created_at, last_seen_at, expires_at, absolute_expires_at, ip, user_agent)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		tokenHash, userID, csrf, now, now, expires.UTC().Format(time.RFC3339Nano),
		absoluteExpires.UTC().Format(time.RFC3339Nano), ip, userAgent); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE users SET last_login_at = ?, updated_at = ? WHERE id = ?`, now, now, userID); err != nil {
		return err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: "user", ActorID: userID, Action: "auth.login",
		ResourceType: "session", ResourceID: tokenHash, SourceIP: ip,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) GetSession(ctx context.Context, tokenHash string) (Session, error) {
	var out Session
	var created, lastSeen, expires, absolute string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, user_id, csrf, created_at, COALESCE(last_seen_at,''), expires_at,
		       COALESCE(absolute_expires_at,'')
		FROM sessions WHERE id = ?`, tokenHash).
		Scan(&out.ID, &out.UserID, &out.CSRF, &created, &lastSeen, &expires, &absolute)
	if err != nil {
		return Session{}, err
	}
	out.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	out.LastSeenAt, _ = time.Parse(time.RFC3339Nano, lastSeen)
	out.ExpiresAt, _ = time.Parse(time.RFC3339Nano, expires)
	out.AbsoluteExpiresAt, _ = time.Parse(time.RFC3339Nano, absolute)
	now := time.Now().UTC()
	expired := !out.ExpiresAt.IsZero() && now.After(out.ExpiresAt)
	if !out.AbsoluteExpiresAt.IsZero() && now.After(out.AbsoluteExpiresAt) {
		expired = true
	}
	if expired {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, tokenHash)
		return Session{}, sql.ErrNoRows
	}
	return out, nil
}

// TouchSession extends the idle deadline after real user activity. The absolute
// deadline is never extended.
func (s *Store) TouchSession(ctx context.Context, tokenHash string, expires time.Time) error {
	deadline := expires.UTC().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx, `
		UPDATE sessions SET last_seen_at = ?, expires_at =
			CASE WHEN absolute_expires_at IS NOT NULL AND absolute_expires_at < ?
				THEN absolute_expires_at ELSE ? END
		WHERE id = ?`, Now(), deadline, deadline, tokenHash)
	return err
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash, userID, ip string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, tokenHash); err != nil {
		return err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: "user", ActorID: userID, Action: "auth.logout",
		ResourceType: "session", ResourceID: tokenHash, SourceIP: ip,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) PurgeExpiredSessions(ctx context.Context) error {
	now := Now()
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM sessions WHERE expires_at < ? OR
		 (absolute_expires_at IS NOT NULL AND absolute_expires_at < ?)`, now, now)
	return err
}
