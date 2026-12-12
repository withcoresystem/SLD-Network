package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

func (s *Store) CreateTemplate(ctx context.Context, name, description, folderID, siteID string,
	tags []string, content json.RawMessage, actorID, ip string) (TemplateSummary, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return TemplateSummary{}, fmt.Errorf("template name is required")
	}
	if folderID != "" {
		if _, err := s.GetTemplateFolder(ctx, folderID); err != nil {
			return TemplateSummary{}, fmt.Errorf("folder not found")
		}
	}
	if len(content) > 0 {
		if err := validTemplateContent(content); err != nil {
			return TemplateSummary{}, err
		}
	}
	id := NewID("tpl")
	now := Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TemplateSummary{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO templates(
		id, name, description, folder_id, site_id, status, owner_id, latest_version, created_at, updated_at)
		VALUES (?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), 'draft', NULLIF(?, ''), 0, ?, ?)`,
		id, name, strings.TrimSpace(description), folderID, siteID, actorID, now, now); err != nil {
		return TemplateSummary{}, err
	}
	if err := s.replaceTemplateTags(ctx, tx, id, tags); err != nil {
		return TemplateSummary{}, err
	}
	if err := s.reindexTemplate(ctx, tx, id); err != nil {
		return TemplateSummary{}, err
	}
	if len(content) > 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO template_drafts(
			template_id, base_version, revision, content_json, updated_by, updated_at)
			VALUES (?, 0, 1, ?, NULLIF(?, ''), ?)`, id, string(content), actorID, now); err != nil {
			return TemplateSummary{}, err
		}
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "template.created",
		ResourceType: "template", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": name, "folder": folderID, "tags": tags},
	}); err != nil {
		return TemplateSummary{}, err
	}
	if err := tx.Commit(); err != nil {
		return TemplateSummary{}, err
	}
	return s.GetTemplate(ctx, id, actorID)
}

type UpdateTemplateInput struct {
	Name        *string
	Description *string
	FolderID    *string
	SiteID      *string
	Tags        *[]string
}

func (s *Store) UpdateTemplateMetadata(ctx context.Context, id string, in UpdateTemplateInput, actorID, ip string) (TemplateSummary, error) {
	existing, err := s.GetTemplate(ctx, id, actorID)
	if err != nil {
		return TemplateSummary{}, err
	}
	name := existing.Name
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
	}
	if name == "" {
		return TemplateSummary{}, fmt.Errorf("template name is required")
	}
	description := existing.Description
	if in.Description != nil {
		description = strings.TrimSpace(*in.Description)
	}
	folderID := existing.FolderID
	if in.FolderID != nil {
		folderID = strings.TrimSpace(*in.FolderID)
	}
	if folderID != "" {
		if _, err := s.GetTemplateFolder(ctx, folderID); err != nil {
			return TemplateSummary{}, fmt.Errorf("folder not found")
		}
	}
	siteID := existing.SiteID
	if in.SiteID != nil {
		siteID = strings.TrimSpace(*in.SiteID)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TemplateSummary{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE templates SET name = ?, description = ?,
		folder_id = NULLIF(?, ''), site_id = NULLIF(?, ''), updated_at = ? WHERE id = ?`,
		name, description, folderID, siteID, Now(), id); err != nil {
		return TemplateSummary{}, err
	}
	if in.Tags != nil {
		if err := s.replaceTemplateTags(ctx, tx, id, *in.Tags); err != nil {
			return TemplateSummary{}, err
		}
	}
	if err := s.reindexTemplate(ctx, tx, id); err != nil {
		return TemplateSummary{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "template.updated",
		ResourceType: "template", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": name, "folder": folderID, "tags": in.Tags},
	}); err != nil {
		return TemplateSummary{}, err
	}
	if err := tx.Commit(); err != nil {
		return TemplateSummary{}, err
	}
	return s.GetTemplate(ctx, id, actorID)
}

func (s *Store) ArchiveTemplate(ctx context.Context, id, actorID, ip string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE templates SET status = 'archived', updated_at = ? WHERE id = ?`, Now(), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "template.archived",
		ResourceType: "template", ResourceID: id, SourceIP: ip,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SaveDraft(ctx context.Context, templateID string, content json.RawMessage,
	baseVersion, expectedRevision int, actorID string) (TemplateDraft, error) {
	if err := validTemplateContent(content); err != nil {
		return TemplateDraft{}, err
	}
	var latest int
	var status string
	if err := s.db.QueryRowContext(ctx,
		`SELECT latest_version, status FROM templates WHERE id = ?`, templateID).
		Scan(&latest, &status); err != nil {
		return TemplateDraft{}, err
	}
	if status == "archived" {
		return TemplateDraft{}, fmt.Errorf("template is archived")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TemplateDraft{}, err
	}
	defer tx.Rollback()

	var currentRev int
	err = tx.QueryRowContext(ctx,
		`SELECT revision FROM template_drafts WHERE template_id = ?`, templateID).Scan(&currentRev)
	switch {
	case err == sql.ErrNoRows:
		if expectedRevision > 0 {
			return TemplateDraft{}, ErrRevisionConflict
		}
		now := Now()
		if _, err := tx.ExecContext(ctx, `INSERT INTO template_drafts(
			template_id, base_version, revision, content_json, updated_by, updated_at)
			VALUES (?, ?, 1, ?, NULLIF(?, ''), ?)`,
			templateID, latest, string(content), actorID, now); err != nil {
			return TemplateDraft{}, err
		}
	case err != nil:
		return TemplateDraft{}, err
	default:
		if expectedRevision > 0 && expectedRevision != currentRev {
			return TemplateDraft{}, ErrRevisionConflict
		}
		if _, err := tx.ExecContext(ctx, `UPDATE template_drafts SET base_version = ?,
			revision = revision + 1, content_json = ?, updated_by = NULLIF(?, ''), updated_at = ?
			WHERE template_id = ?`, latest, string(content), actorID, Now(), templateID); err != nil {
			return TemplateDraft{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE templates SET updated_at = ? WHERE id = ?`, Now(), templateID); err != nil {
		return TemplateDraft{}, err
	}
	if err := tx.Commit(); err != nil {
		return TemplateDraft{}, err
	}
	return s.GetDraft(ctx, templateID)
}

func (s *Store) GetDraft(ctx context.Context, templateID string) (TemplateDraft, error) {
	var d TemplateDraft
	var content string
	err := s.db.QueryRowContext(ctx, `SELECT template_id, base_version, revision, content_json,
		COALESCE(updated_by,''), updated_at FROM template_drafts WHERE template_id = ?`, templateID).
		Scan(&d.TemplateID, &d.BaseVersion, &d.Revision, &content, &d.UpdatedBy, &d.UpdatedAt)
	if err != nil {
		return TemplateDraft{}, err
	}
	d.Content = json.RawMessage(content)
	return d, nil
}

func (s *Store) DeleteDraft(ctx context.Context, templateID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM template_drafts WHERE template_id = ?`, templateID)
	return err
}

func (s *Store) PublishDraft(ctx context.Context, templateID, changelog, actorID, ip string) (TemplateVersion, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TemplateVersion{}, err
	}
	defer tx.Rollback()

	var latest int
	if err := tx.QueryRowContext(ctx,
		`SELECT latest_version FROM templates WHERE id = ?`, templateID).Scan(&latest); err != nil {
		return TemplateVersion{}, err
	}
	var content, updatedAt string
	var baseVersion int
	if err := tx.QueryRowContext(ctx, `SELECT content_json, base_version, updated_at
		FROM template_drafts WHERE template_id = ?`, templateID).
		Scan(&content, &baseVersion, &updatedAt); err != nil {
		return TemplateVersion{}, err
	}
	_ = baseVersion
	version := latest + 1
	id := NewID("tplv")
	now := Now()
	hash := contentHash(json.RawMessage(content))
	schemaVersion := schemaVersionFromContent(json.RawMessage(content))
	if _, err := tx.ExecContext(ctx, `INSERT INTO template_versions(
		id, template_id, version, schema_version, content_json, content_hash, changelog,
		created_by, created_at, published_by, published_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, NULLIF(?, ''), ?)`,
		id, templateID, version, schemaVersion, content, hash, strings.TrimSpace(changelog),
		actorID, now, actorID, now); err != nil {
		return TemplateVersion{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE templates SET latest_version = ?, status = 'published',
		updated_at = ?, last_used_at = ? WHERE id = ?`, version, now, now, templateID); err != nil {
		return TemplateVersion{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM template_drafts WHERE template_id = ?`, templateID); err != nil {
		return TemplateVersion{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "template.published",
		ResourceType: "template", ResourceID: templateID, SourceIP: ip,
		Metadata: map[string]any{"version": version, "hash": hash},
	}); err != nil {
		return TemplateVersion{}, err
	}
	if err := tx.Commit(); err != nil {
		return TemplateVersion{}, err
	}
	return s.GetTemplateVersion(ctx, templateID, version)
}

func schemaVersionFromContent(content json.RawMessage) int {
	var probe struct {
		SchemaVersion int `json:"schemaVersion"`
	}
	if json.Unmarshal(content, &probe) == nil && probe.SchemaVersion > 0 {
		return probe.SchemaVersion
	}
	return 2
}

func (s *Store) ListTemplateVersions(ctx context.Context, templateID string) ([]TemplateVersion, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, template_id, version, schema_version,
		content_json, content_hash, COALESCE(changelog,''), COALESCE(created_by,''), created_at,
		COALESCE(published_by,''), published_at FROM template_versions
		WHERE template_id = ? ORDER BY version DESC`, templateID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TemplateVersion{}
	for rows.Next() {
		v, err := scanTemplateVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) GetTemplateVersion(ctx context.Context, templateID string, version int) (TemplateVersion, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, template_id, version, schema_version,
		content_json, content_hash, COALESCE(changelog,''), COALESCE(created_by,''), created_at,
		COALESCE(published_by,''), published_at FROM template_versions
		WHERE template_id = ? AND version = ?`, templateID, version)
	return scanTemplateVersion(row)
}

type versionScanner interface {
	Scan(dest ...any) error
}

func scanTemplateVersion(row versionScanner) (TemplateVersion, error) {
	var v TemplateVersion
	var content string
	if err := row.Scan(&v.ID, &v.TemplateID, &v.Version, &v.SchemaVersion, &content,
		&v.ContentHash, &v.Changelog, &v.CreatedBy, &v.CreatedAt, &v.PublishedBy, &v.PublishedAt); err != nil {
		return TemplateVersion{}, err
	}
	v.Content = json.RawMessage(content)
	return v, nil
}

func (s *Store) replaceTemplateTags(ctx context.Context, tx *sql.Tx, templateID string, tags []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM template_tag_map WHERE template_id = ?`, templateID); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, raw := range tags {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		var id string
		err := tx.QueryRowContext(ctx, `SELECT id FROM template_tags WHERE name = ? COLLATE NOCASE`, name).Scan(&id)
		if err == sql.ErrNoRows {
			id = NewID("tag")
			if _, err := tx.ExecContext(ctx, `INSERT INTO template_tags(id, name) VALUES (?, ?)`, id, name); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO template_tag_map(template_id, tag_id) VALUES (?, ?)`, templateID, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SetFavorite(ctx context.Context, userID, templateID string, favorite bool) error {
	if favorite {
		_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO template_favorites(user_id, template_id, created_at)
			VALUES (?, ?, ?)`, userID, templateID, Now())
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM template_favorites WHERE user_id = ? AND template_id = ?`,
		userID, templateID)
	return err
}

func (s *Store) RecordRecent(ctx context.Context, userID, templateID string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO template_recent(user_id, template_id, last_opened_at, open_count)
		VALUES (?, ?, ?, 1)
		ON CONFLICT(user_id, template_id) DO UPDATE SET last_opened_at=excluded.last_opened_at,
			open_count=template_recent.open_count + 1`, userID, templateID, Now())
	return err
}

func (s *Store) ListRecentTemplates(ctx context.Context, userID string, limit int) ([]TemplateSummary, error) {
	limit = normalizeLimit(limit)
	rows, err := s.db.QueryContext(ctx, `SELECT template_id FROM template_recent
		WHERE user_id = ? ORDER BY last_opened_at DESC LIMIT ?`, userID, limit)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	out := make([]TemplateSummary, 0, len(ids))
	for _, id := range ids {
		t, err := s.GetTemplate(ctx, id, userID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func (s *Store) SetTemplateThumbnail(ctx context.Context, templateID, assetID, actorID, ip string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE templates SET thumbnail_asset_id = NULLIF(?, ''), updated_at = ? WHERE id = ?`,
		assetID, Now(), templateID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "template.thumbnail_changed",
		ResourceType: "template", ResourceID: templateID, SourceIP: ip,
		Metadata: map[string]any{"assetId": assetID},
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) AttachTemplateAsset(ctx context.Context, templateID, assetID, role, actorID, ip string) error {
	if role == "" {
		role = "asset"
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT OR IGNORE INTO template_assets(template_id, asset_id, role) VALUES (?, ?, ?)`,
		templateID, assetID, role); err != nil {
		return err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "template.asset_added",
		ResourceType: "template", ResourceID: templateID, SourceIP: ip,
		Metadata: map[string]any{"assetId": assetID, "role": role},
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// RestoreVersion copies a published version back into the draft so it can be
// edited and republished without rewriting immutable history.
func (s *Store) RestoreVersion(ctx context.Context, templateID string, version int, actorID, ip string) (TemplateDraft, error) {
	if version < 1 {
		return TemplateDraft{}, fmt.Errorf("invalid version")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TemplateDraft{}, err
	}
	defer tx.Rollback()

	var latest int
	var status string
	if err := tx.QueryRowContext(ctx,
		`SELECT latest_version, status FROM templates WHERE id = ?`, templateID).
		Scan(&latest, &status); err != nil {
		return TemplateDraft{}, err
	}
	if status == "archived" {
		return TemplateDraft{}, fmt.Errorf("template is archived")
	}
	var content string
	if err := tx.QueryRowContext(ctx,
		`SELECT content_json FROM template_versions WHERE template_id = ? AND version = ?`,
		templateID, version).Scan(&content); err != nil {
		return TemplateDraft{}, err
	}
	if err := validTemplateContent(json.RawMessage(content)); err != nil {
		return TemplateDraft{}, err
	}

	now := Now()
	var currentRev int
	err = tx.QueryRowContext(ctx,
		`SELECT revision FROM template_drafts WHERE template_id = ?`, templateID).Scan(&currentRev)
	switch {
	case err == sql.ErrNoRows:
		if _, err := tx.ExecContext(ctx, `INSERT INTO template_drafts(
			template_id, base_version, revision, content_json, updated_by, updated_at)
			VALUES (?, ?, 1, ?, NULLIF(?, ''), ?)`,
			templateID, latest, content, actorID, now); err != nil {
			return TemplateDraft{}, err
		}
	case err != nil:
		return TemplateDraft{}, err
	default:
		if _, err := tx.ExecContext(ctx, `UPDATE template_drafts SET base_version = ?,
			revision = revision + 1, content_json = ?, updated_by = NULLIF(?, ''), updated_at = ?
			WHERE template_id = ?`, latest, content, actorID, now, templateID); err != nil {
			return TemplateDraft{}, err
		}
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE templates SET updated_at = ? WHERE id = ?`, now, templateID); err != nil {
		return TemplateDraft{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "template.version_restored",
		ResourceType: "template", ResourceID: templateID, SourceIP: ip,
		Metadata: map[string]any{"version": version},
	}); err != nil {
		return TemplateDraft{}, err
	}
	if err := tx.Commit(); err != nil {
		return TemplateDraft{}, err
	}
	return s.GetDraft(ctx, templateID)
}

func (s *Store) CreateTemplateTag(ctx context.Context, name, actorID, ip string) (TemplateTag, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return TemplateTag{}, fmt.Errorf("tag name is required")
	}
	var existing string
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM template_tags WHERE name = ? COLLATE NOCASE`, name).Scan(&existing)
	if err == nil {
		return TemplateTag{}, fmt.Errorf("tag %q already exists", name)
	}
	if err != sql.ErrNoRows {
		return TemplateTag{}, err
	}
	id := NewID("tag")
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TemplateTag{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO template_tags(id, name) VALUES (?, ?)`, id, name); err != nil {
		return TemplateTag{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "template.tag_created",
		ResourceType: "template_tag", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": name},
	}); err != nil {
		return TemplateTag{}, err
	}
	if err := tx.Commit(); err != nil {
		return TemplateTag{}, err
	}
	return TemplateTag{ID: id, Name: name}, nil
}

func (s *Store) UpdateTemplateTag(ctx context.Context, id, name, actorID, ip string) (TemplateTag, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return TemplateTag{}, fmt.Errorf("tag name is required")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TemplateTag{}, err
	}
	defer tx.Rollback()
	var current string
	if err := tx.QueryRowContext(ctx, `SELECT name FROM template_tags WHERE id = ?`, id).Scan(&current); err != nil {
		return TemplateTag{}, err
	}
	var duplicate int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM template_tags WHERE name = ? COLLATE NOCASE AND id != ?`, name, id).
		Scan(&duplicate); err != nil {
		return TemplateTag{}, err
	}
	if duplicate > 0 {
		return TemplateTag{}, fmt.Errorf("tag %q already exists", name)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE template_tags SET name = ? WHERE id = ?`, name, id); err != nil {
		return TemplateTag{}, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT template_id FROM template_tag_map WHERE tag_id = ?`, id)
	if err != nil {
		return TemplateTag{}, err
	}
	var templateIDs []string
	for rows.Next() {
		var templateID string
		if err := rows.Scan(&templateID); err != nil {
			rows.Close()
			return TemplateTag{}, err
		}
		templateIDs = append(templateIDs, templateID)
	}
	if err := rows.Close(); err != nil {
		return TemplateTag{}, err
	}
	for _, templateID := range templateIDs {
		if err := s.reindexTemplate(ctx, tx, templateID); err != nil {
			return TemplateTag{}, err
		}
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "template.tag_updated",
		ResourceType: "template_tag", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": name, "previous": current},
	}); err != nil {
		return TemplateTag{}, err
	}
	if err := tx.Commit(); err != nil {
		return TemplateTag{}, err
	}
	return TemplateTag{ID: id, Name: name, Count: len(templateIDs)}, nil
}

func (s *Store) DeleteTemplateTag(ctx context.Context, id, actorID, ip string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var name string
	if err := tx.QueryRowContext(ctx, `SELECT name FROM template_tags WHERE id = ?`, id).Scan(&name); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT template_id FROM template_tag_map WHERE tag_id = ?`, id)
	if err != nil {
		return err
	}
	var templateIDs []string
	for rows.Next() {
		var templateID string
		if err := rows.Scan(&templateID); err != nil {
			rows.Close()
			return err
		}
		templateIDs = append(templateIDs, templateID)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM template_tags WHERE id = ?`, id); err != nil {
		return err
	}
	for _, templateID := range templateIDs {
		if err := s.reindexTemplate(ctx, tx, templateID); err != nil {
			return err
		}
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "template.tag_deleted",
		ResourceType: "template_tag", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": name, "templates": len(templateIDs)},
	}); err != nil {
		return err
	}
	return tx.Commit()
}
