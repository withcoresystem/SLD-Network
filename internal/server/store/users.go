package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type CreateUserInput struct {
	Username     string
	DisplayName  string
	Email        string
	PasswordHash string
	Roles        []string
	PrimaryRole  string
}

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (s *Store) CreateUser(ctx context.Context, in CreateUserInput, actorID, ip string) (User, error) {
	username := strings.TrimSpace(in.Username)
	if username == "" {
		return User{}, fmt.Errorf("username is required")
	}
	if in.PasswordHash == "" {
		return User{}, fmt.Errorf("password is required")
	}
	roles, err := s.roleIDs(ctx, in.Roles)
	if err != nil {
		return User{}, err
	}
	primary := strings.TrimSpace(in.PrimaryRole)
	if primary == "" {
		primary = roles[0]
	}
	if !contains(roles, primary) {
		return User{}, fmt.Errorf("primary role must be one of the assigned roles")
	}

	id := NewID("usr")
	now := Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO users(id, username, display_name, email, password_hash, active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 1, ?, ?)`,
		id, username, strings.TrimSpace(in.DisplayName), strings.TrimSpace(in.Email),
		in.PasswordHash, now, now); err != nil {
		return User{}, fmt.Errorf("create user: %w", err)
	}
	for _, role := range roles {
		isPrimary := 0
		if role == primary {
			isPrimary = 1
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO user_roles(user_id, role_id, is_primary, assigned_at, assigned_by)
			VALUES (?, ?, ?, ?, NULLIF(?, ''))`, id, role, isPrimary, now, actorID); err != nil {
			return User{}, err
		}
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID,
		Action: "user.created", ResourceType: "user", ResourceID: id,
		SourceIP: ip, Metadata: map[string]any{"username": username, "roles": roles, "primary": primary},
	}); err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return s.GetUserByID(ctx, id)
}

type UpdateUserInput struct {
	DisplayName *string
	Email       *string
	Active      *bool
	Roles       []string
	PrimaryRole *string
}

func (s *Store) UpdateUser(ctx context.Context, id string, in UpdateUserInput, actorID, ip string) (User, error) {
	existing, err := s.GetUserByID(ctx, id)
	if err != nil {
		return User{}, err
	}
	display := existing.DisplayName
	if in.DisplayName != nil {
		display = strings.TrimSpace(*in.DisplayName)
	}
	email := existing.Email
	if in.Email != nil {
		email = strings.TrimSpace(*in.Email)
	}
	active := existing.Active
	if in.Active != nil {
		active = *in.Active
	}
	roles := make([]string, 0, len(existing.Roles))
	for _, r := range existing.Roles {
		roles = append(roles, r.ID)
	}
	if in.Roles != nil {
		roles = in.Roles
	}
	roles, err = s.roleIDs(ctx, roles)
	if err != nil {
		return User{}, err
	}
	primary := existing.PrimaryRole
	if in.PrimaryRole != nil {
		primary = strings.TrimSpace(*in.PrimaryRole)
	}
	if primary == "" {
		primary = roles[0]
	}
	if !contains(roles, primary) {
		return User{}, fmt.Errorf("primary role must be one of the assigned roles")
	}

	wasAdmin := false
	for _, r := range existing.Roles {
		if r.ID == "admin" {
			wasAdmin = true
		}
	}
	willAdmin := contains(roles, "admin") && active
	if wasAdmin && !willAdmin {
		n, err := s.activeAdminCount(ctx)
		if err != nil {
			return User{}, err
		}
		if n <= 1 {
			return User{}, fmt.Errorf("cannot remove the last active administrator")
		}
	}

	now := Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		UPDATE users SET display_name = ?, email = ?, active = ?, updated_at = ? WHERE id = ?`,
		display, email, boolInt(active), now, id); err != nil {
		return User{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_roles WHERE user_id = ?`, id); err != nil {
		return User{}, err
	}
	for _, role := range roles {
		isPrimary := 0
		if role == primary {
			isPrimary = 1
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO user_roles(user_id, role_id, is_primary, assigned_at, assigned_by)
			VALUES (?, ?, ?, ?, NULLIF(?, ''))`, id, role, isPrimary, now, actorID); err != nil {
			return User{}, err
		}
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID,
		Action: "user.updated", ResourceType: "user", ResourceID: id,
		SourceIP: ip, Metadata: map[string]any{
			"before": map[string]any{"display_name": existing.DisplayName, "email": existing.Email,
				"active": existing.Active, "roles": roleIDsOf(existing.Roles), "primary": existing.PrimaryRole},
			"after": map[string]any{"display_name": display, "email": email,
				"active": active, "roles": roles, "primary": primary},
		},
	}); err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return s.GetUserByID(ctx, id)
}

func (s *Store) SetUserPassword(ctx context.Context, id, passwordHash, actorID, ip string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?`, passwordHash, Now(), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	// An administrator resetting another account's password revokes that
	// account's sessions. Changing your own password keeps the current login.
	if id != actorID {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id); err != nil {
			return err
		}
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID,
		Action: "user.password_changed", ResourceType: "user", ResourceID: id, SourceIP: ip,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) activeAdminCount(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(DISTINCT u.id) FROM users u
		JOIN user_roles ur ON ur.user_id = u.id
		WHERE u.active = 1 AND ur.role_id = 'admin'`).Scan(&n)
	return n, err
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func actorType(id string) string {
	if strings.TrimSpace(id) == "" {
		return "system"
	}
	return "user"
}

func roleIDsOf(roles []Role) []string {
	out := make([]string, 0, len(roles))
	for _, r := range roles {
		out = append(out, r.ID)
	}
	return out
}

// DeleteUser permanently removes an account. The last active administrator is
// protected; audit events keep the deleted username for traceability.
func (s *Store) DeleteUser(ctx context.Context, id, actorID, ip string) error {
	user, err := s.GetUserByID(ctx, id)
	if err != nil {
		return err
	}
	if id == actorID {
		return fmt.Errorf("cannot delete the account you are signed in with")
	}
	isAdmin := false
	for _, role := range user.Roles {
		if role.ID == "admin" {
			isAdmin = true
		}
	}
	if isAdmin && user.Active {
		n, err := s.activeAdminCount(ctx)
		if err != nil {
			return err
		}
		if n <= 1 {
			return fmt.Errorf("cannot delete the last active administrator")
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "user.deleted",
		ResourceType: "user", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"username": user.Username, "roles": roleIDsOf(user.Roles), "primary": user.PrimaryRole},
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// ResetAdmin restores an administrator account from the server CLI: it sets a
// new password, re-enables the account, ensures the admin role and clears
// sessions. If the username does not exist, it is created.
func (s *Store) ResetAdmin(ctx context.Context, username, passwordHash string) (User, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return User{}, fmt.Errorf("username is required")
	}
	if passwordHash == "" {
		return User{}, fmt.Errorf("password is required")
	}
	user, _, err := s.GetUserByUsername(ctx, username)
	if errors.Is(err, sql.ErrNoRows) {
		return s.CreateUser(ctx, CreateUserInput{
			Username: username, DisplayName: username, PasswordHash: passwordHash,
			Roles: []string{"admin"}, PrimaryRole: "admin",
		}, "", "")
	}
	if err != nil {
		return User{}, err
	}
	now := Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`UPDATE users SET password_hash = ?, active = 1, updated_at = ? WHERE id = ?`,
		passwordHash, now, user.ID); err != nil {
		return User{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE user_roles SET is_primary = 0 WHERE user_id = ?`, user.ID); err != nil {
		return User{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO user_roles(user_id, role_id, is_primary, assigned_at)
		 VALUES (?, 'admin', 1, ?)
		 ON CONFLICT(user_id, role_id) DO UPDATE SET is_primary = 1, assigned_at = excluded.assigned_at`,
		user.ID, now); err != nil {
		return User{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, user.ID); err != nil {
		return User{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: "system", Action: "user.admin_reset_cli", ResourceType: "user",
		ResourceID: user.ID, Metadata: map[string]any{"username": username},
	}); err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return s.GetUserByID(ctx, user.ID)
}
