package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

type RolePermissionMatrix struct {
	Roles       []Role              `json:"roles"`
	Permissions []Permission        `json:"permissions"`
	Assignments map[string][]string `json:"assignments"`
}

func (s *Store) GetRolePermissionMatrix(ctx context.Context) (RolePermissionMatrix, error) {
	roles, err := s.ListRoles(ctx)
	if err != nil {
		return RolePermissionMatrix{}, err
	}
	permissions, err := s.ListPermissions(ctx)
	if err != nil {
		return RolePermissionMatrix{}, err
	}
	assignments := make(map[string][]string, len(roles))
	for _, role := range roles {
		assignments[role.ID] = []string{}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT role_id, permission_id FROM role_permissions ORDER BY role_id, permission_id`)
	if err != nil {
		return RolePermissionMatrix{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var roleID, permissionID string
		if err := rows.Scan(&roleID, &permissionID); err != nil {
			return RolePermissionMatrix{}, err
		}
		assignments[roleID] = append(assignments[roleID], permissionID)
	}
	return RolePermissionMatrix{Roles: roles, Permissions: permissions, Assignments: assignments}, rows.Err()
}

func (s *Store) UpdateRolePermissions(ctx context.Context, roleID string, permissionIDs []string, actorID, ip string) error {
	roleID = strings.TrimSpace(roleID)
	if roleID == "" {
		return fmt.Errorf("role is required")
	}
	if roleID == "admin" {
		return fmt.Errorf("administrator permissions are implicit and cannot be edited")
	}
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM roles WHERE id = ?`, roleID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return sql.ErrNoRows
	}
	permissionIDs = uniqueSorted(permissionIDs)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM role_permissions WHERE role_id = ?`, roleID); err != nil {
		return err
	}
	for _, permissionID := range permissionIDs {
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM permissions WHERE id = ?`, permissionID).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			return fmt.Errorf("unknown permission %q", permissionID)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO role_permissions(role_id, permission_id) VALUES (?, ?)`, roleID, permissionID); err != nil {
			return err
		}
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "role.permissions_updated",
		ResourceType: "role", ResourceID: roleID, SourceIP: ip,
		Metadata: map[string]any{"permissions": permissionIDs},
	}); err != nil {
		return err
	}
	return tx.Commit()
}
