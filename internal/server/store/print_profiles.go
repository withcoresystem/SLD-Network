package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/withcoresystem/sld-network/internal/formatdata"
)

type PrintProfile struct {
	ID              string                            `json:"id"`
	Name            string                            `json:"name"`
	Description     string                            `json:"description,omitempty"`
	ConnectorID     string                            `json:"connectorId"`
	ConnectorName   string                            `json:"connectorName,omitempty"`
	Query           string                            `json:"query,omitempty"`
	Params          map[string]string                 `json:"params,omitempty"`
	Formats         map[string]formatdata.FieldFormat `json:"formats,omitempty"`
	TemplateID      string                            `json:"templateId"`
	TemplateName    string                            `json:"templateName,omitempty"`
	TemplateVersion int                               `json:"templateVersion"`
	PrinterID       string                            `json:"printerId"`
	PrinterName     string                            `json:"printerName,omitempty"`
	Copies          int                               `json:"copies"`
	RowLimit        int                               `json:"rowLimit"`
	Mode            string                            `json:"mode"`
	Enabled         bool                              `json:"enabled"`
	FolderID        string                            `json:"folderId,omitempty"`
	FolderName      string                            `json:"folderName,omitempty"`
	CreatedBy       string                            `json:"createdBy,omitempty"`
	CreatedAt       string                            `json:"createdAt"`
	UpdatedAt       string                            `json:"updatedAt"`
}

type PrintProfileInput struct {
	Name            string                            `json:"name"`
	Description     string                            `json:"description"`
	ConnectorID     string                            `json:"connectorId"`
	Query           string                            `json:"query"`
	Params          map[string]string                 `json:"params"`
	Formats         map[string]formatdata.FieldFormat `json:"formats"`
	TemplateID      string                            `json:"templateId"`
	TemplateVersion int                               `json:"templateVersion"`
	PrinterID       string                            `json:"printerId"`
	Copies          int                               `json:"copies"`
	RowLimit        int                               `json:"rowLimit"`
	Mode            string                            `json:"mode"`
	Enabled         bool                              `json:"enabled"`
	FolderID        string                            `json:"folderId"`
}

const profileSelect = `SELECT pr.id, pr.name, pr.description, pr.connector_id, COALESCE(c.name,''),
	pr.query_text, COALESCE(pr.params_json,'{}'), pr.template_id, COALESCE(t.name,''),
	pr.template_version, pr.printer_id, COALESCE(p.name,''), pr.copies, pr.row_limit,
	pr.mode, pr.enabled, COALESCE(pr.folder_id,''), COALESCE(f.name,''),
	COALESCE(pr.created_by,''), pr.created_at, pr.updated_at, COALESCE(pr.formats_json,'{}')
	FROM print_profiles pr
	LEFT JOIN connectors c ON c.id = pr.connector_id
	LEFT JOIN templates t ON t.id = pr.template_id
	LEFT JOIN printers p ON p.id = pr.printer_id
	LEFT JOIN template_folders f ON f.id = pr.folder_id`

func scanPrintProfile(row printerScanner) (PrintProfile, error) {
	var item PrintProfile
	var params, formats string
	var enabled int
	if err := row.Scan(&item.ID, &item.Name, &item.Description, &item.ConnectorID, &item.ConnectorName,
		&item.Query, &params, &item.TemplateID, &item.TemplateName, &item.TemplateVersion,
		&item.PrinterID, &item.PrinterName, &item.Copies, &item.RowLimit, &item.Mode, &enabled,
		&item.FolderID, &item.FolderName, &item.CreatedBy, &item.CreatedAt, &item.UpdatedAt, &formats); err != nil {
		return PrintProfile{}, err
	}
	item.Enabled = enabled == 1
	if params != "" {
		_ = json.Unmarshal([]byte(params), &item.Params)
	}
	if formats != "" {
		_ = json.Unmarshal([]byte(formats), &item.Formats)
	}
	return item, nil
}

func (s *Store) validatePrintProfileInput(ctx context.Context, in PrintProfileInput) (PrintProfileInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.ConnectorID = strings.TrimSpace(in.ConnectorID)
	in.Query = strings.TrimSpace(in.Query)
	in.TemplateID = strings.TrimSpace(in.TemplateID)
	in.PrinterID = strings.TrimSpace(in.PrinterID)
	in.Mode = strings.ToLower(strings.TrimSpace(in.Mode))
	in.FolderID = strings.TrimSpace(in.FolderID)
	if in.Params == nil {
		in.Params = map[string]string{}
	}
	if in.Formats == nil {
		in.Formats = map[string]formatdata.FieldFormat{}
	}
	if err := formatdata.Validate(in.Formats); err != nil {
		return in, err
	}
	if in.Name == "" {
		return in, fmt.Errorf("profile name is required")
	}
	if in.ConnectorID == "" {
		return in, fmt.Errorf("connector is required")
	}
	connector, err := s.GetConnector(ctx, in.ConnectorID)
	if err != nil {
		return in, fmt.Errorf("connector not found")
	}
	switch connector.Kind {
	case "postgres", "mysql", "sqlserver", "sqlite":
		if in.Query == "" && strings.TrimSpace(connector.Query) == "" {
			return in, fmt.Errorf("query is required")
		}
	}
	if in.TemplateID == "" {
		return in, fmt.Errorf("template is required")
	}
	tpl, err := s.GetTemplate(ctx, in.TemplateID, "")
	if err != nil {
		return in, fmt.Errorf("template not found")
	}
	if in.TemplateVersion < 0 {
		return in, fmt.Errorf("template version must be 0 (latest) or positive")
	}
	if in.TemplateVersion == 0 {
		if tpl.LatestVersion < 1 {
			return in, fmt.Errorf("template has no published version")
		}
	} else if _, err := s.GetTemplateVersion(ctx, in.TemplateID, in.TemplateVersion); err != nil {
		return in, fmt.Errorf("template version %d not found", in.TemplateVersion)
	}
	if in.PrinterID == "" {
		return in, fmt.Errorf("printer is required")
	}
	printer, err := s.GetPrinter(ctx, in.PrinterID)
	if err != nil {
		return in, fmt.Errorf("printer not found")
	}
	if !printer.Enabled {
		return in, fmt.Errorf("printer is disabled")
	}
	if in.Copies == 0 {
		in.Copies = 1
	}
	if in.Copies < 1 || in.Copies > 99 {
		return in, fmt.Errorf("copies must be between 1 and 99")
	}
	if in.RowLimit == 0 {
		in.RowLimit = 100
	}
	if in.RowLimit < 1 || in.RowLimit > 5000 {
		return in, fmt.Errorf("row limit must be between 1 and 5000")
	}
	if in.Mode == "" {
		in.Mode = "per_row"
	}
	switch in.Mode {
	case "per_row", "first_row":
	default:
		return in, fmt.Errorf("mode must be per_row or first_row")
	}
	return in, nil
}

func (s *Store) CreatePrintProfile(ctx context.Context, in PrintProfileInput, actorID, ip string) (PrintProfile, error) {
	in, err := s.validatePrintProfileInput(ctx, in)
	if err != nil {
		return PrintProfile{}, err
	}
	params, err := json.Marshal(in.Params)
	if err != nil {
		return PrintProfile{}, err
	}
	formats, err := json.Marshal(in.Formats)
	if err != nil {
		return PrintProfile{}, err
	}
	id := NewID("prf")
	now := Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PrintProfile{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO print_profiles(
		id, name, description, connector_id, query_text, params_json, formats_json,
		template_id, template_version, printer_id, copies, row_limit, mode,
		enabled, folder_id, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?)`,
		id, in.Name, in.Description, in.ConnectorID, in.Query, string(params), string(formats),
		in.TemplateID, in.TemplateVersion, in.PrinterID, in.Copies, in.RowLimit, in.Mode,
		boolInt(in.Enabled), in.FolderID, actorID, now, now); err != nil {
		return PrintProfile{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "print_profile.created",
		ResourceType: "print_profile", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": in.Name, "connector": in.ConnectorID,
			"template": in.TemplateID, "printer": in.PrinterID, "mode": in.Mode,
			"formats": len(in.Formats)},
	}); err != nil {
		return PrintProfile{}, err
	}
	if err := tx.Commit(); err != nil {
		return PrintProfile{}, err
	}
	return s.GetPrintProfile(ctx, id)
}

func (s *Store) UpdatePrintProfile(ctx context.Context, id string, in PrintProfileInput, actorID, ip string) (PrintProfile, error) {
	in, err := s.validatePrintProfileInput(ctx, in)
	if err != nil {
		return PrintProfile{}, err
	}
	params, err := json.Marshal(in.Params)
	if err != nil {
		return PrintProfile{}, err
	}
	formats, err := json.Marshal(in.Formats)
	if err != nil {
		return PrintProfile{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PrintProfile{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE print_profiles SET name = ?, description = ?,
		connector_id = ?, query_text = ?, params_json = ?, formats_json = ?, template_id = ?,
		template_version = ?, printer_id = ?, copies = ?, row_limit = ?, mode = ?,
		enabled = ?, folder_id = NULLIF(?, ''), updated_at = ? WHERE id = ?`,
		in.Name, in.Description, in.ConnectorID, in.Query, string(params), string(formats), in.TemplateID,
		in.TemplateVersion, in.PrinterID, in.Copies, in.RowLimit, in.Mode,
		boolInt(in.Enabled), in.FolderID, Now(), id)
	if err != nil {
		return PrintProfile{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return PrintProfile{}, sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "print_profile.updated",
		ResourceType: "print_profile", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": in.Name, "enabled": in.Enabled, "formats": len(in.Formats)},
	}); err != nil {
		return PrintProfile{}, err
	}
	if err := tx.Commit(); err != nil {
		return PrintProfile{}, err
	}
	return s.GetPrintProfile(ctx, id)
}

func (s *Store) DeletePrintProfile(ctx context.Context, id, actorID, ip string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM print_profiles WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "print_profile.deleted",
		ResourceType: "print_profile", ResourceID: id, SourceIP: ip,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) GetPrintProfile(ctx context.Context, id string) (PrintProfile, error) {
	row := s.db.QueryRowContext(ctx, profileSelect+` WHERE pr.id = ?`, id)
	return scanPrintProfile(row)
}

func (s *Store) ListPrintProfilesScoped(ctx context.Context, folderIDs []string, restricted bool) ([]PrintProfile, error) {
	where := ""
	args := []any{}
	if restricted {
		if len(folderIDs) == 0 {
			return []PrintProfile{}, nil
		}
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(folderIDs)), ",")
		where = " WHERE pr.folder_id IN (" + placeholders + ")"
		for _, id := range folderIDs {
			args = append(args, id)
		}
	}
	rows, err := s.db.QueryContext(ctx, profileSelect+where+`
		ORDER BY pr.enabled DESC, pr.name COLLATE NOCASE`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PrintProfile{}
	for rows.Next() {
		item, err := scanPrintProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
