package store

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
)

// ErrTemplateInUse is returned when a template still has print jobs, schedules
// or batches and therefore cannot be hard-deleted.
var ErrTemplateInUse = errors.New("template is referenced by print history")

// TemplateFolderID returns the folder assigned to a template (empty for
// unfiled templates).
func (s *Store) TemplateFolderID(ctx context.Context, templateID string) (string, error) {
	var folderID string
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(folder_id, '') FROM templates WHERE id = ?`, templateID).Scan(&folderID)
	return folderID, err
}

// UserTemplateFolderScope returns the template folders a user may access,
// including descendants, and whether folder restrictions apply. Admin and IT
// users always see every folder. A user with no scope rows is unrestricted.
func (s *Store) UserTemplateFolderScope(ctx context.Context, userID string) ([]string, bool, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, false, nil
	}
	var privileged int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM user_roles WHERE user_id = ? AND role_id IN ('admin', 'it')`, userID).
		Scan(&privileged); err != nil {
		return nil, false, err
	}
	if privileged > 0 {
		return nil, false, nil
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT scope_type, scope_id FROM user_scopes WHERE user_id = ?`, userID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	hasScope := false
	global := false
	allowed := map[string]bool{}
	for rows.Next() {
		var kind, id string
		if err := rows.Scan(&kind, &id); err != nil {
			return nil, false, err
		}
		hasScope = true
		switch kind {
		case "global":
			global = true
		case "template_folder":
			if strings.TrimSpace(id) != "" {
				allowed[id] = true
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if !hasScope || global || len(allowed) == 0 {
		return nil, false, nil
	}

	children := map[string][]string{}
	folders, err := s.db.QueryContext(ctx,
		`SELECT id, COALESCE(parent_id, '') FROM template_folders`)
	if err != nil {
		return nil, false, err
	}
	for folders.Next() {
		var id, parent string
		if err := folders.Scan(&id, &parent); err != nil {
			folders.Close()
			return nil, false, err
		}
		if parent != "" {
			children[parent] = append(children[parent], id)
		}
	}
	if err := folders.Close(); err != nil {
		return nil, false, err
	}

	queue := make([]string, 0, len(allowed))
	for id := range allowed {
		queue = append(queue, id)
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, child := range children[id] {
			if !allowed[child] {
				allowed[child] = true
				queue = append(queue, child)
			}
		}
	}
	out := make([]string, 0, len(allowed))
	for id := range allowed {
		out = append(out, id)
	}
	sort.Strings(out)
	return out, true, nil
}

// TemplateFolderAccess lists users explicitly assigned to a folder scope.
func (s *Store) TemplateFolderAccess(ctx context.Context, folderID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT user_id FROM user_scopes
		 WHERE scope_type = 'template_folder' AND scope_id = ?
		 ORDER BY user_id`, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// SetTemplateFolderAccess replaces the users assigned to a folder scope.
func (s *Store) SetTemplateFolderAccess(ctx context.Context, folderID string, userIDs []string, actorID, ip string) error {
	folderID = strings.TrimSpace(folderID)
	if folderID == "" {
		return sql.ErrNoRows
	}
	if _, err := s.GetTemplateFolder(ctx, folderID); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM user_scopes WHERE scope_type = 'template_folder' AND scope_id = ?`, folderID); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, userID := range userIDs {
		userID = strings.TrimSpace(userID)
		if userID == "" || seen[userID] {
			continue
		}
		seen[userID] = true
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO user_scopes(user_id, scope_type, scope_id) VALUES (?, 'template_folder', ?)`,
			userID, folderID); err != nil {
			return err
		}
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "template.folder_access_changed",
		ResourceType: "template_folder", ResourceID: folderID, SourceIP: ip,
		Metadata: map[string]any{"userIds": userIDs},
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// AssetUsedByFolders reports whether an asset is attached to a template in one
// of the allowed folders.
func (s *Store) AssetUsedByFolders(ctx context.Context, assetID string, folderIDs []string) (bool, error) {
	if len(folderIDs) == 0 {
		return false, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(folderIDs)), ",")
	args := make([]any, 0, len(folderIDs)+1)
	args = append(args, assetID)
	for _, id := range folderIDs {
		args = append(args, id)
	}
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM template_assets ta
		 JOIN templates t ON t.id = ta.template_id
		 WHERE ta.asset_id = ? AND t.folder_id IN (`+placeholders+`)`, args...).Scan(&n)
	return n > 0, err
}

// DeleteTemplate hard-deletes a template and its versions when no print
// history references it. Templates used by jobs, schedules or batches must be
// archived instead so reprints stay reproducible.
func (s *Store) DeleteTemplate(ctx context.Context, templateID, actorID, ip string) error {
	templateID = strings.TrimSpace(templateID)
	if templateID == "" {
		return sql.ErrNoRows
	}
	if _, err := s.GetTemplate(ctx, templateID, ""); err != nil {
		return err
	}
	for _, table := range []string{"print_jobs", "print_schedules", "print_batches"} {
		var n int
		if err := s.db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM `+table+` WHERE template_id = ?`, templateID).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ErrTemplateInUse
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM template_versions WHERE template_id = ?`, templateID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM template_search WHERE template_id = ?`, templateID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM templates WHERE id = ?`, templateID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "template.deleted",
		ResourceType: "template", ResourceID: templateID, SourceIP: ip,
	}); err != nil {
		return err
	}
	return tx.Commit()
}
