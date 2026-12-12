package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var (
	ErrRevisionConflict = errors.New("template draft revision conflict")
	ErrFolderNotEmpty   = errors.New("template folder is not empty")
)

type TemplateFolder struct {
	ID        string `json:"id"`
	ParentID  string `json:"parentId,omitempty"`
	SiteID    string `json:"siteId,omitempty"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	SortOrder int    `json:"sortOrder"`
	CreatedAt string `json:"createdAt"`
}

type TemplateTag struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count,omitempty"`
}

type TemplateSummary struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Description      string   `json:"description,omitempty"`
	FolderID         string   `json:"folderId,omitempty"`
	SiteID           string   `json:"siteId,omitempty"`
	Status           string   `json:"status"`
	OwnerID          string   `json:"ownerId,omitempty"`
	LatestVersion    int      `json:"latestVersion"`
	ThumbnailAssetID string   `json:"thumbnailAssetId,omitempty"`
	CreatedAt        string   `json:"createdAt"`
	UpdatedAt        string   `json:"updatedAt"`
	LastUsedAt       string   `json:"lastUsedAt,omitempty"`
	Tags             []string `json:"tags"`
	Favorite         bool     `json:"favorite"`
	DraftRevision    int      `json:"draftRevision,omitempty"`
}

type TemplateDraft struct {
	TemplateID  string          `json:"templateId"`
	BaseVersion int             `json:"baseVersion"`
	Revision    int             `json:"revision"`
	Content     json.RawMessage `json:"content"`
	UpdatedBy   string          `json:"updatedBy,omitempty"`
	UpdatedAt   string          `json:"updatedAt"`
}

type TemplateVersion struct {
	ID            string          `json:"id"`
	TemplateID    string          `json:"templateId"`
	Version       int             `json:"version"`
	SchemaVersion int             `json:"schemaVersion"`
	Content       json.RawMessage `json:"content"`
	ContentHash   string          `json:"contentHash"`
	Changelog     string          `json:"changelog,omitempty"`
	CreatedBy     string          `json:"createdBy,omitempty"`
	CreatedAt     string          `json:"createdAt"`
	PublishedBy   string          `json:"publishedBy,omitempty"`
	PublishedAt   string          `json:"publishedAt"`
}

type TemplateFilter struct {
	UserID           string
	Query            string
	FolderID         string
	Tag              string
	Status           string
	Favorite         bool
	Limit            int
	Offset           int
	Restricted       bool
	AllowedFolderIDs []string
}

func normalizeLimit(limit int) int {
	if limit <= 0 {
		return 50
	}
	if limit > 200 {
		return 200
	}
	return limit
}

func (s *Store) ListTemplates(ctx context.Context, f TemplateFilter) ([]TemplateSummary, error) {
	limit := normalizeLimit(f.Limit)
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	where := []string{"1=1"}
	args := []any{}
	from := "templates t"
	if strings.TrimSpace(f.Query) != "" {
		from = "template_search JOIN templates t ON t.id = template_search.template_id"
		where = append(where, "template_search MATCH ?")
		args = append(args, ftsQuery(f.Query))
	}
	if f.FolderID != "" {
		where = append(where, "t.folder_id = ?")
		args = append(args, f.FolderID)
	}
	if f.Status != "" {
		where = append(where, "t.status = ?")
		args = append(args, f.Status)
	}
	if f.Tag != "" {
		where = append(where, `EXISTS (
			SELECT 1 FROM template_tag_map tm JOIN template_tags tt ON tt.id = tm.tag_id
			WHERE tm.template_id = t.id AND tt.name = ?)`)
		args = append(args, f.Tag)
	}
	if f.Favorite {
		if f.UserID == "" {
			return []TemplateSummary{}, nil
		}
		where = append(where, `EXISTS (
			SELECT 1 FROM template_favorites tf WHERE tf.template_id = t.id AND tf.user_id = ?)`)
		args = append(args, f.UserID)
	}
	if f.Restricted {
		if len(f.AllowedFolderIDs) == 0 {
			return []TemplateSummary{}, nil
		}
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(f.AllowedFolderIDs)), ",")
		where = append(where, `t.folder_id IN (`+placeholders+`)`)
		for _, id := range f.AllowedFolderIDs {
			args = append(args, id)
		}
	}
	args = append(args, limit, offset)
	query := `SELECT t.id, t.name, COALESCE(t.description,''), COALESCE(t.folder_id,''),
		COALESCE(t.site_id,''), t.status, COALESCE(t.owner_id,''), t.latest_version,
		COALESCE(t.thumbnail_asset_id,''), t.created_at, t.updated_at, COALESCE(t.last_used_at,'')
		FROM ` + from + ` WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY t.updated_at DESC LIMIT ? OFFSET ?`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TemplateSummary{}
	for rows.Next() {
		var t TemplateSummary
		if err := rows.Scan(&t.ID, &t.Name, &t.Description, &t.FolderID, &t.SiteID,
			&t.Status, &t.OwnerID, &t.LatestVersion, &t.ThumbnailAssetID,
			&t.CreatedAt, &t.UpdatedAt, &t.LastUsedAt); err != nil {
			return nil, err
		}
		if err := s.fillTemplateMeta(ctx, &t, f.UserID); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetTemplate(ctx context.Context, id, userID string) (TemplateSummary, error) {
	var t TemplateSummary
	err := s.db.QueryRowContext(ctx, `SELECT id, name, COALESCE(description,''), COALESCE(folder_id,''),
		COALESCE(site_id,''), status, COALESCE(owner_id,''), latest_version,
		COALESCE(thumbnail_asset_id,''), created_at, updated_at, COALESCE(last_used_at,'')
		FROM templates WHERE id = ?`, id).
		Scan(&t.ID, &t.Name, &t.Description, &t.FolderID, &t.SiteID, &t.Status,
			&t.OwnerID, &t.LatestVersion, &t.ThumbnailAssetID, &t.CreatedAt, &t.UpdatedAt, &t.LastUsedAt)
	if err != nil {
		return TemplateSummary{}, err
	}
	if err := s.fillTemplateMeta(ctx, &t, userID); err != nil {
		return TemplateSummary{}, err
	}
	return t, nil
}

func (s *Store) fillTemplateMeta(ctx context.Context, t *TemplateSummary, userID string) error {
	rows, err := s.db.QueryContext(ctx, `SELECT tt.name FROM template_tag_map tm
		JOIN template_tags tt ON tt.id = tm.tag_id WHERE tm.template_id = ? ORDER BY tt.name`, t.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	t.Tags = []string{}
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return err
		}
		t.Tags = append(t.Tags, tag)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if userID != "" {
		var n int
		err := s.db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM template_favorites WHERE user_id = ? AND template_id = ?`,
			userID, t.ID).Scan(&n)
		if err != nil {
			return err
		}
		t.Favorite = n > 0
	}
	var rev sql.NullInt64
	err = s.db.QueryRowContext(ctx,
		`SELECT revision FROM template_drafts WHERE template_id = ?`, t.ID).Scan(&rev)
	if err == nil {
		t.DraftRevision = int(rev.Int64)
	} else if err != sql.ErrNoRows {
		return err
	}
	return nil
}

func ftsQuery(q string) string {
	fields := strings.Fields(q)
	if len(fields) == 0 {
		return `""`
	}
	for i, f := range fields {
		f = strings.ReplaceAll(f, `"`, `""`)
		fields[i] = `"` + f + `"`
	}
	return strings.Join(fields, " AND ")
}

func contentHash(raw json.RawMessage) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func validTemplateContent(raw json.RawMessage) error {
	if len(raw) == 0 || !json.Valid(raw) {
		return fmt.Errorf("template content must be valid JSON")
	}
	return nil
}

func (s *Store) reindexTemplate(ctx context.Context, tx *sql.Tx, templateID string) error {
	var name, description string
	if err := tx.QueryRowContext(ctx,
		`SELECT name, COALESCE(description,'') FROM templates WHERE id = ?`, templateID).
		Scan(&name, &description); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT tt.name FROM template_tag_map tm
		JOIN template_tags tt ON tt.id = tm.tag_id WHERE tm.template_id = ?`, templateID)
	if err != nil {
		return err
	}
	var tags []string
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			rows.Close()
			return err
		}
		tags = append(tags, tag)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM template_search WHERE template_id = ?`, templateID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO template_search(template_id, name, description, tags) VALUES (?, ?, ?, ?)`,
		templateID, name, description, strings.Join(tags, " "))
	return err
}

func (s *Store) ListTemplateTags(ctx context.Context) ([]TemplateTag, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT tt.id, tt.name, COUNT(tm.template_id)
		FROM template_tags tt LEFT JOIN template_tag_map tm ON tm.tag_id = tt.id
		GROUP BY tt.id, tt.name ORDER BY tt.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TemplateTag{}
	for rows.Next() {
		var t TemplateTag
		if err := rows.Scan(&t.ID, &t.Name, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) ListTemplateFolders(ctx context.Context) ([]TemplateFolder, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, COALESCE(parent_id,''), COALESCE(site_id,''),
		name, slug, sort_order, created_at FROM template_folders ORDER BY sort_order, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TemplateFolder{}
	for rows.Next() {
		var f TemplateFolder
		if err := rows.Scan(&f.ID, &f.ParentID, &f.SiteID, &f.Name, &f.Slug, &f.SortOrder, &f.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) CreateTemplateFolder(ctx context.Context, name, parentID, siteID, actorID, ip string) (TemplateFolder, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return TemplateFolder{}, fmt.Errorf("folder name is required")
	}
	if parentID != "" {
		if _, err := s.GetTemplateFolder(ctx, parentID); err != nil {
			return TemplateFolder{}, fmt.Errorf("parent folder not found")
		}
	}
	slug := slugify(name)
	for i := 2; ; i++ {
		var n int
		if err := s.db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM template_folders WHERE COALESCE(parent_id,'') = ? AND slug = ?`,
			parentID, slug).Scan(&n); err != nil {
			return TemplateFolder{}, err
		}
		if n == 0 {
			break
		}
		slug = slugify(name) + "-" + strconv.Itoa(i)
	}
	id := NewID("fld")
	now := Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TemplateFolder{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO template_folders(id, parent_id, site_id, name, slug, created_by, created_at)
		VALUES (?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, NULLIF(?, ''), ?)`,
		id, parentID, siteID, name, slug, actorID, now); err != nil {
		return TemplateFolder{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "template.folder_created",
		ResourceType: "template_folder", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": name, "parent": parentID},
	}); err != nil {
		return TemplateFolder{}, err
	}
	if err := tx.Commit(); err != nil {
		return TemplateFolder{}, err
	}
	return s.GetTemplateFolder(ctx, id)
}

func (s *Store) GetTemplateFolder(ctx context.Context, id string) (TemplateFolder, error) {
	var f TemplateFolder
	err := s.db.QueryRowContext(ctx, `SELECT id, COALESCE(parent_id,''), COALESCE(site_id,''),
		name, slug, sort_order, created_at FROM template_folders WHERE id = ?`, id).
		Scan(&f.ID, &f.ParentID, &f.SiteID, &f.Name, &f.Slug, &f.SortOrder, &f.CreatedAt)
	return f, err
}

func (s *Store) UpdateTemplateFolder(ctx context.Context, id, name string, sortOrder int, actorID, ip string) (TemplateFolder, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return TemplateFolder{}, fmt.Errorf("folder name is required")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TemplateFolder{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE template_folders SET name = ?, sort_order = ? WHERE id = ?`,
		name, sortOrder, id)
	if err != nil {
		return TemplateFolder{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return TemplateFolder{}, sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "template.folder_updated",
		ResourceType: "template_folder", ResourceID: id, SourceIP: ip,
	}); err != nil {
		return TemplateFolder{}, err
	}
	if err := tx.Commit(); err != nil {
		return TemplateFolder{}, err
	}
	return s.GetTemplateFolder(ctx, id)
}

func (s *Store) DeleteTemplateFolder(ctx context.Context, id, actorID, ip string) error {
	var children, templates int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM template_folders WHERE parent_id = ?`, id).Scan(&children); err != nil {
		return err
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM templates WHERE folder_id = ?`, id).Scan(&templates); err != nil {
		return err
	}
	if children > 0 || templates > 0 {
		return ErrFolderNotEmpty
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM user_scopes WHERE scope_type = 'template_folder' AND scope_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM template_folders WHERE id = ?`, id); err != nil {
		return err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "template.folder_deleted",
		ResourceType: "template_folder", ResourceID: id, SourceIP: ip,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func slugify(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case r == ' ' || r == '-' || r == '_' || r == '.':
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "folder"
	}
	return out
}
