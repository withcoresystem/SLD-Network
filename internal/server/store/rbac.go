package store

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
)

type Role struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	BuiltIn     bool   `json:"builtIn"`
}

type User struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email,omitempty"`
	Active      bool   `json:"active"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
	LastLoginAt string `json:"lastLoginAt,omitempty"`
	Roles       []Role `json:"roles"`
	PrimaryRole string `json:"primaryRole,omitempty"`
}

type Principal struct {
	User        User
	Roles       []Role
	Permissions map[string]bool
}

func (p *Principal) IsAdmin() bool {
	for _, r := range p.Roles {
		if r.ID == "admin" {
			return true
		}
	}
	return false
}

func (p *Principal) Has(permission string) bool {
	if p == nil {
		return false
	}
	if p.IsAdmin() {
		return true
	}
	return p.Permissions[permission]
}

type Permission struct {
	ID          string `json:"id"`
	Description string `json:"description"`
}

var builtinPermissions = []Permission{
	{"template.read", "View templates"},
	{"template.write", "Create and edit template drafts"},
	{"template.publish", "Publish or archive templates"},
	{"template.delete", "Delete templates"},
	{"template.import", "Import .sld templates"},
	{"template.export", "Export .sld templates"},
	{"print.submit", "Submit print jobs"},
	{"print.cancel", "Cancel own print jobs"},
	{"print.reprint", "Reprint jobs"},
	{"print.manage", "Manage any print job and queue"},
	{"job.read", "Read print jobs and events"},
	{"printer.read", "View printers"},
	{"printer.manage", "Create and change printers"},
	{"protocol.read", "View protocol packs"},
	{"protocol.manage", "Create and edit protocol packs"},
	{"protocol.publish", "Publish protocol packs"},
	{"connector.read", "View connectors"},
	{"connector.use", "Use published connectors"},
	{"connector.manage", "Create and edit connectors"},
	{"connector.test", "Test and preview connectors"},
	{"dataset.read", "View datasets"},
	{"dataset.preview", "Preview datasets"},
	{"user.read", "View users and roles"},
	{"user.manage", "Create and change users"},
	{"role.manage", "Assign roles and permissions"},
	{"settings.read", "View settings"},
	{"settings.manage", "Change settings"},
	{"branding.read", "View branding"},
	{"branding.manage", "Change branding and logo"},
	{"backup.read", "View backups"},
	{"backup.manage", "Run and configure backups"},
	{"backup.restore", "Restore backups"},
	{"audit.read", "Read audit events"},
	{"audit.export", "Export audit events"},
	{"notification.read", "View notification settings"},
	{"notification.manage", "Change notification settings"},
	{"notification.test", "Send test notifications"},
	{"agent.read", "View print agents"},
	{"agent.manage", "Enroll and change agents"},
	{"agent.revoke", "Revoke agents"},
	{"agent.update", "Update agent software"},
}

type roleSeed struct {
	id          string
	name        string
	description string
	permissions []string
}

var builtinRoles = []roleSeed{
	{
		id: "admin", name: "Administrator",
		description: "Full system access",
	},
	{
		id: "it", name: "IT / Integrator",
		description: "Printers, agents, connectors, protocol packs, operations",
		permissions: []string{
			"template.read", "print.submit", "print.cancel", "print.reprint", "print.manage",
			"job.read", "printer.read", "printer.manage", "protocol.read", "protocol.manage",
			"protocol.publish", "connector.read", "connector.use", "connector.manage",
			"connector.test", "dataset.read", "dataset.preview", "user.read", "settings.read",
			"branding.read", "branding.manage", "backup.read", "backup.manage", "backup.restore",
			"audit.read", "audit.export", "notification.read", "notification.manage",
			"notification.test", "agent.read", "agent.manage", "agent.revoke", "agent.update",
		},
	},
	{
		id: "designer", name: "Designer",
		description: "Create and publish label templates",
		permissions: []string{
			"template.read", "template.write", "template.publish", "template.delete",
			"template.import", "template.export", "print.submit", "print.reprint", "job.read",
			"printer.read", "protocol.read", "connector.read", "dataset.read", "dataset.preview",
			"branding.read",
		},
	},
	{
		id: "operator", name: "Operator",
		description: "Print published labels and reprint jobs",
		permissions: []string{
			"template.read", "print.submit", "print.cancel", "print.reprint", "job.read",
			"printer.read", "dataset.read", "dataset.preview", "branding.read",
		},
	},
	{
		id: "auditor", name: "Auditor",
		description: "Read-only audit and job review",
		permissions: []string{
			"audit.read", "audit.export", "job.read", "template.read", "printer.read",
			"agent.read", "connector.read", "dataset.read", "branding.read",
		},
	},
}

func (s *Store) SeedRBAC(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	now := Now()
	for _, p := range builtinPermissions {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO permissions(id, description) VALUES (?, ?)
			 ON CONFLICT(id) DO UPDATE SET description=excluded.description`,
			p.ID, p.Description); err != nil {
			return err
		}
	}

	for _, r := range builtinRoles {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO roles(id, name, description, built_in, created_at) VALUES (?, ?, ?, 1, ?)
			 ON CONFLICT(id) DO UPDATE SET name=excluded.name, description=excluded.description`,
			r.id, r.name, r.description, now); err != nil {
			return err
		}
		var existing int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM role_permissions WHERE role_id = ?`, r.id).Scan(&existing); err != nil {
			return err
		}
		if existing > 0 && r.id != "admin" {
			continue
		}
		perms := r.permissions
		if r.id == "admin" {
			perms = make([]string, 0, len(builtinPermissions))
			for _, p := range builtinPermissions {
				perms = append(perms, p.ID)
			}
		}
		for _, p := range perms {
			if _, err := tx.ExecContext(ctx,
				`INSERT OR IGNORE INTO role_permissions(role_id, permission_id) VALUES (?, ?)`,
				r.id, p); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *Store) GetUserByID(ctx context.Context, id string) (User, error) {
	var u User
	var active int
	var hash string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, username, display_name, COALESCE(email,''), password_hash, active,
		        created_at, updated_at, COALESCE(last_login_at,'')
		 FROM users WHERE id = ?`, id).
		Scan(&u.ID, &u.Username, &u.DisplayName, &u.Email, &hash, &active,
			&u.CreatedAt, &u.UpdatedAt, &u.LastLoginAt)
	if err != nil {
		return User{}, err
	}
	u.Active = active == 1
	u.Roles, u.PrimaryRole, err = s.rolesForUser(ctx, u.ID)
	if err != nil {
		return User{}, err
	}
	return u, nil
}

func (s *Store) GetUserByUsername(ctx context.Context, username string) (User, string, error) {
	username = strings.TrimSpace(username)
	var u User
	var hash string
	var active int
	err := s.db.QueryRowContext(ctx,
		`SELECT id, username, display_name, COALESCE(email,''), password_hash, active,
		        created_at, updated_at, COALESCE(last_login_at,'')
		 FROM users WHERE username = ? COLLATE NOCASE`, username).
		Scan(&u.ID, &u.Username, &u.DisplayName, &u.Email, &hash, &active, &u.CreatedAt, &u.UpdatedAt, &u.LastLoginAt)
	if err != nil {
		return User{}, "", err
	}
	u.Active = active == 1
	u.Roles, u.PrimaryRole, err = s.rolesForUser(ctx, u.ID)
	if err != nil {
		return User{}, "", err
	}
	return u, hash, nil
}

func (s *Store) rolesForUser(ctx context.Context, userID string) ([]Role, string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT r.id, r.name, r.description, r.built_in, ur.is_primary
		 FROM user_roles ur JOIN roles r ON r.id = ur.role_id
		 WHERE ur.user_id = ?
		 ORDER BY ur.is_primary DESC, r.name`, userID)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var roles []Role
	var primary string
	for rows.Next() {
		var r Role
		var builtin, isPrimary int
		if err := rows.Scan(&r.ID, &r.Name, &r.Description, &builtin, &isPrimary); err != nil {
			return nil, "", err
		}
		r.BuiltIn = builtin == 1
		roles = append(roles, r)
		if isPrimary == 1 {
			primary = r.ID
		}
	}
	return roles, primary, rows.Err()
}

func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, username, display_name, COALESCE(email,''), active, created_at, updated_at,
		        COALESCE(last_login_at,'') FROM users ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		var active int
		if err := rows.Scan(&u.ID, &u.Username, &u.DisplayName, &u.Email, &active,
			&u.CreatedAt, &u.UpdatedAt, &u.LastLoginAt); err != nil {
			return nil, err
		}
		u.Active = active == 1
		u.Roles, u.PrimaryRole, err = s.rolesForUser(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) PermissionsForRoles(ctx context.Context, roles []Role) (map[string]bool, error) {
	out := map[string]bool{}
	for _, r := range roles {
		if r.ID == "admin" {
			rows, err := s.db.QueryContext(ctx, `SELECT id FROM permissions`)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var p string
				if err := rows.Scan(&p); err != nil {
					rows.Close()
					return nil, err
				}
				out[p] = true
			}
			if err := rows.Close(); err != nil {
				return nil, err
			}
			continue
		}
		rows, err := s.db.QueryContext(ctx,
			`SELECT permission_id FROM role_permissions WHERE role_id = ?`, r.ID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var p string
			if err := rows.Scan(&p); err != nil {
				rows.Close()
				return nil, err
			}
			out[p] = true
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Store) LoadPrincipal(ctx context.Context, userID string) (*Principal, error) {
	u, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !u.Active {
		return nil, sql.ErrNoRows
	}
	perms, err := s.PermissionsForRoles(ctx, u.Roles)
	if err != nil {
		return nil, err
	}
	return &Principal{User: u, Roles: u.Roles, Permissions: perms}, nil
}

func (s *Store) ListRoles(ctx context.Context) ([]Role, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, description, built_in FROM roles ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Role{}
	for rows.Next() {
		var r Role
		var builtin int
		if err := rows.Scan(&r.ID, &r.Name, &r.Description, &builtin); err != nil {
			return nil, err
		}
		r.BuiltIn = builtin == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ListPermissions(ctx context.Context) ([]Permission, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, description FROM permissions ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Permission{}
	for rows.Next() {
		var p Permission
		if err := rows.Scan(&p.ID, &p.Description); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) roleIDs(ctx context.Context, roles []string) ([]string, error) {
	roles = uniqueSorted(roles)
	if len(roles) == 0 {
		return nil, fmt.Errorf("at least one role is required")
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(roles)), ",")
	args := make([]any, len(roles))
	for i, r := range roles {
		args[i] = r
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id FROM roles WHERE id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		found = append(found, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(found) != len(roles) {
		return nil, fmt.Errorf("unknown role")
	}
	return roles, nil
}

func uniqueSorted(in []string) []string {
	m := map[string]bool{}
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v != "" {
			m[v] = true
		}
	}
	out := make([]string, 0, len(m))
	for v := range m {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}
