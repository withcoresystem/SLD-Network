package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type Printer struct {
	ID                 string         `json:"id"`
	Name               string         `json:"name"`
	SiteID             string         `json:"siteId,omitempty"`
	Protocol           string         `json:"protocol"`
	Mode               string         `json:"mode"`
	Address            string         `json:"address"`
	ProtocolConfig     map[string]any `json:"protocolConfig,omitempty"`
	DPI                int            `json:"dpi"`
	Darkness           int            `json:"darkness"`
	Speed              int            `json:"speed"`
	GapMM              float64        `json:"gapMm"`
	OffsetXMM          float64        `json:"offsetXMm"`
	OffsetYMM          float64        `json:"offsetYMm"`
	MediaType          string         `json:"mediaType"`
	Enabled            bool           `json:"enabled"`
	RetryLimit         int            `json:"retryLimit"`
	RetryDelaySeconds  int            `json:"retryDelaySeconds"`
	AgentID            string         `json:"agentId,omitempty"`
	AgentName          string         `json:"agentName,omitempty"`
	CreatedAt          string         `json:"createdAt"`
	UpdatedAt          string         `json:"updatedAt"`
	ActiveJobs         int            `json:"activeJobs,omitempty"`
	FolderID           string         `json:"folderId,omitempty"`
	FolderName         string         `json:"folderName,omitempty"`
	OperatingStart     string         `json:"operatingStart,omitempty"`
	OperatingEnd       string         `json:"operatingEnd,omitempty"`
	OperatingDays      []int          `json:"operatingDays,omitempty"`
	FailureAlerts      bool           `json:"failureAlerts"`
	LastCheckAt        string         `json:"lastCheckAt,omitempty"`
	LastCheckStatus    string         `json:"lastCheckStatus"`
	LastCheckError     string         `json:"lastCheckError,omitempty"`
	LastOfflineAlertAt string         `json:"lastOfflineAlertAt,omitempty"`
}

type PrinterInput struct {
	Name              string         `json:"name"`
	SiteID            string         `json:"siteId"`
	Protocol          string         `json:"protocol"`
	Mode              string         `json:"mode"`
	Address           string         `json:"address"`
	ProtocolConfig    map[string]any `json:"protocolConfig"`
	DPI               int            `json:"dpi"`
	Darkness          int            `json:"darkness"`
	Speed             int            `json:"speed"`
	GapMM             float64        `json:"gapMm"`
	OffsetXMM         float64        `json:"offsetXMm"`
	OffsetYMM         float64        `json:"offsetYMm"`
	MediaType         string         `json:"mediaType"`
	Enabled           bool           `json:"enabled"`
	RetryLimit        int            `json:"retryLimit"`
	RetryDelaySeconds int            `json:"retryDelaySeconds"`
	AgentID           string         `json:"agentId"`
	FolderID          string         `json:"folderId"`
	OperatingStart    string         `json:"operatingStart"`
	OperatingEnd      string         `json:"operatingEnd"`
	OperatingDays     []int          `json:"operatingDays"`
	FailureAlerts     *bool          `json:"failureAlerts"`
}

type PrintJob struct {
	ID              string `json:"id"`
	TemplateID      string `json:"templateId"`
	TemplateName    string `json:"templateName,omitempty"`
	TemplateVersion int    `json:"templateVersion"`
	PrinterID       string `json:"printerId"`
	PrinterName     string `json:"printerName,omitempty"`
	PrinterAddress  string `json:"printerAddress,omitempty"`
	Status          string `json:"status"`
	Copies          int    `json:"copies"`
	Bytes           int    `json:"bytes"`
	PayloadSHA256   string `json:"payloadSha256,omitempty"`
	Error           string `json:"error,omitempty"`
	RequestedBy     string `json:"requestedBy,omitempty"`
	ScheduleID      string `json:"scheduleId,omitempty"`
	BatchID         string `json:"batchId,omitempty"`
	RowIndex        int    `json:"rowIndex,omitempty"`
	Source          string `json:"source,omitempty"`
	Attempts        int    `json:"attempts,omitempty"`
	NextAttemptAt   string `json:"nextAttemptAt,omitempty"`
	ReprintOf       string `json:"reprintOf,omitempty"`
	CreatedAt       string `json:"createdAt"`
	StartedAt       string `json:"startedAt,omitempty"`
	CompletedAt     string `json:"completedAt,omitempty"`
}

type PrintJobEvent struct {
	ID       string          `json:"id"`
	JobID    string          `json:"jobId"`
	Status   string          `json:"status"`
	Message  string          `json:"message,omitempty"`
	ActorID  string          `json:"actorId,omitempty"`
	Metadata json.RawMessage `json:"metadata,omitempty"`
	At       string          `json:"at"`
}

type CreatePrintJobInput struct {
	TemplateID string
	Version    int
	PrinterID  string
	Copies     int
}

type PrintJobFilter struct {
	Status     string
	BatchID    string
	Limit      int
	Offset     int
	Restricted bool
	PrinterIDs []string
}

func normalizePrinterInput(in PrinterInput) (PrinterInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.SiteID = strings.TrimSpace(in.SiteID)
	in.Address = strings.TrimSpace(in.Address)
	in.Protocol = strings.ToLower(strings.TrimSpace(in.Protocol))
	in.Mode = strings.ToLower(strings.TrimSpace(in.Mode))
	in.MediaType = strings.ToLower(strings.TrimSpace(in.MediaType))
	in.AgentID = strings.TrimSpace(in.AgentID)
	in.FolderID = strings.TrimSpace(in.FolderID)
	in.OperatingStart = strings.TrimSpace(in.OperatingStart)
	in.OperatingEnd = strings.TrimSpace(in.OperatingEnd)
	if in.Name == "" {
		return in, fmt.Errorf("printer name is required")
	}
	if in.Address == "" {
		return in, fmt.Errorf("printer address is required")
	}
	if in.Protocol == "" {
		in.Protocol = "zpl"
	}
	if in.ProtocolConfig == nil {
		in.ProtocolConfig = map[string]any{}
	}
	switch in.Protocol {
	case "zpl", "tspl":
		if in.Mode == "" {
			in.Mode = "native"
		}
		if in.Mode != "native" && in.Mode != "raster" {
			return in, fmt.Errorf("mode must be native or raster")
		}
	case "sbpl", "dpl", "ipl":
		// Full-page raster languages keep preview and hardware output exact.
		// Native element encoders are deferred until real hardware validation.
		if in.Mode == "" {
			in.Mode = "raster"
		}
		if in.Mode != "raster" {
			return in, fmt.Errorf("%s currently supports raster mode only", in.Protocol)
		}
	case "sidecar":
		if in.AgentID == "" {
			return in, fmt.Errorf("sidecar protocol requires an agent")
		}
		if in.Mode == "" {
			in.Mode = "sidecar"
		}
		if in.Mode != "sidecar" {
			return in, fmt.Errorf("sidecar protocol requires sidecar mode")
		}
		urlValue, _ := in.ProtocolConfig["url"].(string)
		urlValue = strings.TrimSpace(urlValue)
		if !strings.HasPrefix(urlValue, "http://") && !strings.HasPrefix(urlValue, "https://") {
			return in, fmt.Errorf("sidecar protocol requires protocolConfig.url")
		}
	default:
		return in, fmt.Errorf("protocol must be zpl, tspl, sbpl, dpl, ipl or sidecar")
	}
	if in.DPI == 0 {
		in.DPI = 203
	}
	if in.Protocol == "sidecar" {
		if in.DPI < 72 || in.DPI > 1200 {
			return in, fmt.Errorf("sidecar dpi must be between 72 and 1200")
		}
	} else if in.DPI != 203 && in.DPI != 300 && in.DPI != 600 {
		return in, fmt.Errorf("dpi must be 203, 300 or 600")
	}
	if in.MediaType == "" {
		in.MediaType = "gap"
	}
	switch in.MediaType {
	case "gap", "blackmark", "continuous":
	default:
		return in, fmt.Errorf("media type must be gap, blackmark or continuous")
	}
	if in.Darkness < 0 || in.Darkness > 30 {
		return in, fmt.Errorf("darkness must be between 0 and 30")
	}
	if in.Speed < 0 || in.Speed > 14 {
		return in, fmt.Errorf("speed must be between 0 and 14")
	}
	if in.GapMM < 0 || in.GapMM > 20 {
		return in, fmt.Errorf("gap must be between 0 and 20 mm")
	}
	if in.OffsetXMM < -50 || in.OffsetXMM > 50 || in.OffsetYMM < -50 || in.OffsetYMM > 50 {
		return in, fmt.Errorf("offset must be between -50 and 50 mm")
	}
	if in.RetryLimit < 0 || in.RetryLimit > 10 {
		return in, fmt.Errorf("retry limit must be between 0 and 10")
	}
	if in.RetryDelaySeconds < 0 || in.RetryDelaySeconds > 3600 {
		return in, fmt.Errorf("retry delay must be between 0 and 3600 seconds")
	}
	return in, nil
}

func (s *Store) validatePrinterAgent(ctx context.Context, agentID string) error {
	if agentID == "" {
		return nil
	}
	agent, err := s.GetAgent(ctx, agentID)
	if err != nil {
		return fmt.Errorf("agent not found")
	}
	if agent.Status == "revoked" {
		return fmt.Errorf("agent is revoked")
	}
	return nil
}

func (s *Store) validateSidecarEnabled(ctx context.Context, in PrinterInput) error {
	if in.Protocol != "sidecar" {
		return nil
	}
	settings, err := s.GetSystemSettings(ctx)
	if err != nil {
		return err
	}
	if !settings.SidecarPrintEnabled {
		return fmt.Errorf("print protocol sidecar is disabled in Settings")
	}
	return nil
}

func (s *Store) CreatePrinter(ctx context.Context, in PrinterInput, actorID, ip string) (Printer, error) {
	in, err := normalizePrinterInput(in)
	if err != nil {
		return Printer{}, err
	}
	if err := s.validatePrinterAgent(ctx, in.AgentID); err != nil {
		return Printer{}, err
	}
	if err := s.validateSidecarEnabled(ctx, in); err != nil {
		return Printer{}, err
	}
	if in.Darkness == 0 {
		in.Darkness = 15
	}
	if in.Speed == 0 {
		in.Speed = 4
	}
	if in.GapMM == 0 && in.MediaType != "continuous" {
		in.GapMM = 2
	}
	protocolConfigJSON, err := json.Marshal(in.ProtocolConfig)
	if err != nil {
		return Printer{}, err
	}
	id := NewID("prn")
	now := Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Printer{}, err
	}
	defer tx.Rollback()
	failureAlerts := true
	if in.FailureAlerts != nil {
		failureAlerts = *in.FailureAlerts
	}
	daysJSON, _ := json.Marshal(normalizeOperatingDays(in.OperatingDays))
	if _, err := tx.ExecContext(ctx, `INSERT INTO printers(
		id, name, site_id, protocol, mode, address, protocol_config_json, dpi, darkness, speed, gap_mm,
		offset_x_mm, offset_y_mm, media_type, enabled, retry_limit, retry_delay_seconds,
		agent_id, folder_id, operating_start, operating_end, operating_days, failure_alerts,
		created_at, updated_at)
		VALUES (?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?, ?, ?)`,
		id, in.Name, in.SiteID, in.Protocol, in.Mode, in.Address, string(protocolConfigJSON),
		in.DPI, in.Darkness, in.Speed, in.GapMM, in.OffsetXMM, in.OffsetYMM,
		in.MediaType, boolInt(in.Enabled), in.RetryLimit, in.RetryDelaySeconds,
		in.AgentID, in.FolderID, in.OperatingStart, in.OperatingEnd, string(daysJSON),
		boolInt(failureAlerts), now, now); err != nil {
		return Printer{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "printer.created",
		ResourceType: "printer", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": in.Name, "protocol": in.Protocol, "address": in.Address},
	}); err != nil {
		return Printer{}, err
	}
	if err := tx.Commit(); err != nil {
		return Printer{}, err
	}
	return s.GetPrinter(ctx, id)
}

func (s *Store) ListPrinters(ctx context.Context) ([]Printer, error) {
	return s.ListPrintersScoped(ctx, nil, false)
}

// ListPrintersScoped lists printers, optionally restricted to department folders.
func (s *Store) ListPrintersScoped(ctx context.Context, folderIDs []string, restricted bool) ([]Printer, error) {
	where := " WHERE p.deleted_at IS NULL"
	args := []any{}
	if restricted {
		if len(folderIDs) == 0 {
			return []Printer{}, nil
		}
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(folderIDs)), ",")
		where += " AND p.folder_id IN (" + placeholders + ")"
		for _, id := range folderIDs {
			args = append(args, id)
		}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT p.id, p.name, COALESCE(p.site_id,''), p.protocol,
		p.mode, p.address, p.dpi, p.darkness, p.speed, p.gap_mm, p.offset_x_mm, p.offset_y_mm,
		p.media_type, p.enabled, p.retry_limit, p.retry_delay_seconds,
		COALESCE(p.agent_id,''), COALESCE(a.name,''), p.created_at, p.updated_at,
		(SELECT COUNT(*) FROM print_jobs j WHERE j.printer_id = p.id AND j.status IN ('queued','sending')),
		COALESCE(p.folder_id,''), COALESCE(f.name,''),
		p.operating_start, p.operating_end, p.operating_days, p.failure_alerts,
		COALESCE(p.last_check_at,''), p.last_check_status, COALESCE(p.last_check_error,''),
		COALESCE(p.last_offline_alert_at,''),
		COALESCE(p.protocol_config_json,'{}')
		FROM printers p LEFT JOIN agents a ON a.id = p.agent_id
		LEFT JOIN template_folders f ON f.id = p.folder_id`+where+`
		ORDER BY p.name COLLATE NOCASE`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Printer{}
	for rows.Next() {
		p, err := scanPrinter(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) GetPrinter(ctx context.Context, id string) (Printer, error) {
	row := s.db.QueryRowContext(ctx, `SELECT p.id, p.name, COALESCE(p.site_id,''), p.protocol,
		p.mode, p.address, p.dpi, p.darkness, p.speed, p.gap_mm, p.offset_x_mm, p.offset_y_mm,
		p.media_type, p.enabled, p.retry_limit, p.retry_delay_seconds,
		COALESCE(p.agent_id,''), COALESCE(a.name,''), p.created_at, p.updated_at, 0,
		COALESCE(p.folder_id,''), COALESCE(f.name,''),
		p.operating_start, p.operating_end, p.operating_days, p.failure_alerts,
		COALESCE(p.last_check_at,''), p.last_check_status, COALESCE(p.last_check_error,''),
		COALESCE(p.last_offline_alert_at,''),
		COALESCE(p.protocol_config_json,'{}')
		FROM printers p LEFT JOIN agents a ON a.id = p.agent_id
		LEFT JOIN template_folders f ON f.id = p.folder_id WHERE p.id = ?`, id)
	return scanPrinter(row)
}

func (s *Store) UpdatePrinter(ctx context.Context, id string, in PrinterInput, actorID, ip string) (Printer, error) {
	in, err := normalizePrinterInput(in)
	if err != nil {
		return Printer{}, err
	}
	if err := s.validatePrinterAgent(ctx, in.AgentID); err != nil {
		return Printer{}, err
	}
	if err := s.validateSidecarEnabled(ctx, in); err != nil {
		return Printer{}, err
	}
	protocolConfigJSON, err := json.Marshal(in.ProtocolConfig)
	if err != nil {
		return Printer{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Printer{}, err
	}
	defer tx.Rollback()
	failureAlerts := true
	if in.FailureAlerts != nil {
		failureAlerts = *in.FailureAlerts
	}
	daysJSON, _ := json.Marshal(normalizeOperatingDays(in.OperatingDays))
	res, err := tx.ExecContext(ctx, `UPDATE printers SET name = ?, site_id = NULLIF(?, ''),
		protocol = ?, mode = ?, address = ?, protocol_config_json = ?, dpi = ?, darkness = ?, speed = ?, gap_mm = ?,
		offset_x_mm = ?, offset_y_mm = ?, media_type = ?, enabled = ?, retry_limit = ?,
		retry_delay_seconds = ?, agent_id = NULLIF(?, ''), folder_id = NULLIF(?, ''),
		operating_start = ?, operating_end = ?, operating_days = ?, failure_alerts = ?,
		updated_at = ? WHERE id = ?`,
		in.Name, in.SiteID, in.Protocol, in.Mode, in.Address, string(protocolConfigJSON),
		in.DPI, in.Darkness, in.Speed,
		in.GapMM, in.OffsetXMM, in.OffsetYMM, in.MediaType, boolInt(in.Enabled),
		in.RetryLimit, in.RetryDelaySeconds, in.AgentID, in.FolderID,
		in.OperatingStart, in.OperatingEnd, string(daysJSON), boolInt(failureAlerts), Now(), id)
	if err != nil {
		return Printer{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Printer{}, sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "printer.updated",
		ResourceType: "printer", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": in.Name, "enabled": in.Enabled},
	}); err != nil {
		return Printer{}, err
	}
	if err := tx.Commit(); err != nil {
		return Printer{}, err
	}
	return s.GetPrinter(ctx, id)
}

// DisablePrinter soft-deletes a printer so historical jobs keep their target.
func (s *Store) DisablePrinter(ctx context.Context, id, actorID, ip string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE printers SET enabled = 0, updated_at = ? WHERE id = ?`, Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "printer.disabled",
		ResourceType: "printer", ResourceID: id, SourceIP: ip,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) CreatePrintJob(ctx context.Context, in CreatePrintJobInput, actorID, ip string) (PrintJob, error) {
	if in.Copies < 1 || in.Copies > 99 {
		return PrintJob{}, fmt.Errorf("copies must be between 1 and 99")
	}
	printer, err := s.GetPrinter(ctx, in.PrinterID)
	if err != nil {
		if err == sql.ErrNoRows {
			return PrintJob{}, fmt.Errorf("printer not found")
		}
		return PrintJob{}, err
	}
	if !printer.Enabled {
		return PrintJob{}, fmt.Errorf("printer is disabled")
	}
	tpl, err := s.GetTemplate(ctx, in.TemplateID, "")
	if err != nil {
		return PrintJob{}, fmt.Errorf("template not found")
	}
	version := in.Version
	if version < 1 {
		version = tpl.LatestVersion
	}
	if version < 1 {
		return PrintJob{}, fmt.Errorf("template has no published version")
	}
	if _, err := s.GetTemplateVersion(ctx, in.TemplateID, version); err != nil {
		return PrintJob{}, fmt.Errorf("template version %d not found", version)
	}

	id := NewID("job")
	now := Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PrintJob{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO print_jobs(
		id, template_id, template_version, printer_id, status, copies, requested_by, created_at)
		VALUES (?, ?, ?, ?, 'queued', ?, NULLIF(?, ''), ?)`,
		id, in.TemplateID, version, in.PrinterID, in.Copies, actorID, now); err != nil {
		return PrintJob{}, err
	}
	if err := insertJobEvent(ctx, tx, id, "queued", "Job queued", actorID, nil); err != nil {
		return PrintJob{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "print.queued",
		ResourceType: "print_job", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"template": in.TemplateID, "version": version,
			"printer": in.PrinterID, "copies": in.Copies},
	}); err != nil {
		return PrintJob{}, err
	}
	if err := tx.Commit(); err != nil {
		return PrintJob{}, err
	}
	return s.GetPrintJob(ctx, id)
}

func (s *Store) ListPrintJobs(ctx context.Context, filter PrintJobFilter) ([]PrintJob, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	query := `SELECT j.id, j.template_id, COALESCE(t.name,''), j.template_version,
		j.printer_id, COALESCE(p.name,''), COALESCE(p.address,''), j.status, j.copies,
		j.bytes, COALESCE(j.payload_sha256,''), COALESCE(j.error,''), COALESCE(j.requested_by,''),
		COALESCE(j.schedule_id,''), COALESCE(j.batch_id,''), j.row_index, COALESCE(j.source,'manual'),
		j.attempts, COALESCE(j.next_attempt_at,''), COALESCE(j.reprint_of,''),
		j.created_at, COALESCE(j.started_at,''), COALESCE(j.completed_at,'')
		FROM print_jobs j
		LEFT JOIN templates t ON t.id = j.template_id
		LEFT JOIN printers p ON p.id = j.printer_id`
	args := []any{}
	where := []string{}
	if filter.Status != "" {
		where = append(where, `j.status = ?`)
		args = append(args, filter.Status)
	}
	if filter.BatchID != "" {
		where = append(where, `j.batch_id = ?`)
		args = append(args, filter.BatchID)
	}
	if filter.Restricted {
		if len(filter.PrinterIDs) == 0 {
			return []PrintJob{}, nil
		}
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(filter.PrinterIDs)), ",")
		where = append(where, `j.printer_id IN (`+placeholders+`)`)
		for _, id := range filter.PrinterIDs {
			args = append(args, id)
		}
	}
	if len(where) > 0 {
		query += ` WHERE ` + strings.Join(where, " AND ")
	}
	query += ` ORDER BY j.created_at DESC LIMIT ? OFFSET ?`
	args = append(args, limit, filter.Offset)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PrintJob{}
	for rows.Next() {
		var j PrintJob
		if err := rows.Scan(&j.ID, &j.TemplateID, &j.TemplateName, &j.TemplateVersion,
			&j.PrinterID, &j.PrinterName, &j.PrinterAddress, &j.Status, &j.Copies,
			&j.Bytes, &j.PayloadSHA256, &j.Error, &j.RequestedBy, &j.ScheduleID, &j.BatchID,
			&j.RowIndex, &j.Source, &j.Attempts, &j.NextAttemptAt, &j.ReprintOf,
			&j.CreatedAt, &j.StartedAt, &j.CompletedAt); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Store) GetPrintJob(ctx context.Context, id string) (PrintJob, error) {
	var j PrintJob
	err := s.db.QueryRowContext(ctx, `SELECT j.id, j.template_id, COALESCE(t.name,''), j.template_version,
		j.printer_id, COALESCE(p.name,''), COALESCE(p.address,''), j.status, j.copies,
		j.bytes, COALESCE(j.payload_sha256,''), COALESCE(j.error,''), COALESCE(j.requested_by,''),
		COALESCE(j.schedule_id,''), COALESCE(j.batch_id,''), j.row_index, COALESCE(j.source,'manual'),
		j.attempts, COALESCE(j.next_attempt_at,''), COALESCE(j.reprint_of,''),
		j.created_at, COALESCE(j.started_at,''), COALESCE(j.completed_at,'')
		FROM print_jobs j
		LEFT JOIN templates t ON t.id = j.template_id
		LEFT JOIN printers p ON p.id = j.printer_id
		WHERE j.id = ?`, id).
		Scan(&j.ID, &j.TemplateID, &j.TemplateName, &j.TemplateVersion,
			&j.PrinterID, &j.PrinterName, &j.PrinterAddress, &j.Status, &j.Copies,
			&j.Bytes, &j.PayloadSHA256, &j.Error, &j.RequestedBy, &j.ScheduleID, &j.BatchID,
			&j.RowIndex, &j.Source, &j.Attempts, &j.NextAttemptAt, &j.ReprintOf,
			&j.CreatedAt, &j.StartedAt, &j.CompletedAt)
	return j, err
}

// ClaimNextPrintJob atomically moves the oldest queued job to sending.
func (s *Store) ClaimNextPrintJob(ctx context.Context) (PrintJob, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PrintJob{}, false, err
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx,
		`SELECT j.id FROM print_jobs j JOIN printers p ON p.id = j.printer_id
		 WHERE j.status = 'queued' AND p.agent_id IS NULL
		 AND (j.next_attempt_at IS NULL OR julianday(j.next_attempt_at) <= julianday(?))
		 ORDER BY j.created_at, j.rowid LIMIT 1`, timeText(time.Now().UTC())).Scan(&id)
	if err == sql.ErrNoRows {
		return PrintJob{}, false, nil
	}
	if err != nil {
		return PrintJob{}, false, err
	}
	now := Now()
	res, err := tx.ExecContext(ctx,
		`UPDATE print_jobs SET status = 'sending', started_at = ?, attempts = attempts + 1,
		 next_attempt_at = NULL WHERE id = ? AND status = 'queued'`, now, id)
	if err != nil {
		return PrintJob{}, false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return PrintJob{}, false, nil
	}
	var batchID string
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(batch_id,'') FROM print_jobs WHERE id = ?`, id).Scan(&batchID); err != nil {
		return PrintJob{}, false, err
	}
	if batchID != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE print_batches SET status = 'running',
			started_at = COALESCE(started_at, ?) WHERE id = ?`, now, batchID); err != nil {
			return PrintJob{}, false, err
		}
	}
	if err := insertJobEvent(ctx, tx, id, "sending", "Job started", "", nil); err != nil {
		return PrintJob{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return PrintJob{}, false, err
	}
	job, err := s.GetPrintJob(ctx, id)
	return job, err == nil, err
}

func (s *Store) FinishPrintJob(ctx context.Context, id, status string, bytes int, sha, message, actorID, ip string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE print_jobs SET status = ?, bytes = ?,
		payload_sha256 = NULLIF(?, ''), error = NULLIF(?, ''), completed_at = ?
		WHERE id = ? AND status = 'sending'`,
		status, bytes, sha, message, Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("job is not sending")
	}
	var scheduleID, batchID string
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(schedule_id,''), COALESCE(batch_id,'') FROM print_jobs WHERE id = ?`, id).
		Scan(&scheduleID, &batchID); err != nil {
		return err
	}
	if scheduleID != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE print_schedules SET last_status = ?,
			last_error = NULLIF(?, ''), updated_at = ? WHERE id = ?`,
			status, message, Now(), scheduleID); err != nil {
			return err
		}
	}
	if batchID != "" {
		if err := refreshBatchTx(ctx, tx, batchID); err != nil {
			return err
		}
	}
	eventMessage := "Job sent to printer"
	if status == "failed" {
		eventMessage = "Print failed: " + message
	}
	if err := insertJobEvent(ctx, tx, id, status, eventMessage, actorID, nil); err != nil {
		return err
	}
	action := "print.sent"
	if status == "failed" {
		action = "print.failed"
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: action,
		ResourceType: "print_job", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"bytes": bytes, "error": message},
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) CancelPrintJob(ctx context.Context, id, actorID, ip string) (PrintJob, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PrintJob{}, err
	}
	defer tx.Rollback()
	var current, requestedBy string
	if err := tx.QueryRowContext(ctx,
		`SELECT status, COALESCE(requested_by,'') FROM print_jobs WHERE id = ?`, id).
		Scan(&current, &requestedBy); err != nil {
		return PrintJob{}, err
	}
	if current != "queued" {
		return PrintJob{}, fmt.Errorf("job is %s and can no longer be cancelled", current)
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE print_jobs SET status = 'cancelled', completed_at = ? WHERE id = ? AND status = 'queued'`,
		Now(), id)
	if err != nil {
		return PrintJob{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return PrintJob{}, fmt.Errorf("job is no longer queued")
	}
	var scheduleID, batchID string
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(schedule_id,''), COALESCE(batch_id,'') FROM print_jobs WHERE id = ?`, id).
		Scan(&scheduleID, &batchID); err != nil {
		return PrintJob{}, err
	}
	if scheduleID != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE print_schedules SET last_status = 'cancelled',
			last_error = NULL, updated_at = ? WHERE id = ?`, Now(), scheduleID); err != nil {
			return PrintJob{}, err
		}
	}
	if batchID != "" {
		if err := refreshBatchTx(ctx, tx, batchID); err != nil {
			return PrintJob{}, err
		}
	}
	if err := insertJobEvent(ctx, tx, id, "cancelled", "Job cancelled", actorID, nil); err != nil {
		return PrintJob{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "print.cancelled",
		ResourceType: "print_job", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"requestedBy": requestedBy},
	}); err != nil {
		return PrintJob{}, err
	}
	if err := tx.Commit(); err != nil {
		return PrintJob{}, err
	}
	return s.GetPrintJob(ctx, id)
}

func (s *Store) ListPrintJobEvents(ctx context.Context, jobID string) ([]PrintJobEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, job_id, status, COALESCE(message,''),
		COALESCE(actor_id,''), metadata_json, at FROM print_job_events
		WHERE job_id = ? ORDER BY at`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PrintJobEvent{}
	for rows.Next() {
		var e PrintJobEvent
		var meta string
		if err := rows.Scan(&e.ID, &e.JobID, &e.Status, &e.Message, &e.ActorID, &meta, &e.At); err != nil {
			return nil, err
		}
		e.Metadata = json.RawMessage(meta)
		out = append(out, e)
	}
	return out, rows.Err()
}

func insertJobEvent(ctx context.Context, tx *sql.Tx, jobID, status, message, actorID string, metadata map[string]any) error {
	meta := "{}"
	if metadata != nil {
		raw, err := json.Marshal(metadata)
		if err != nil {
			return err
		}
		meta = string(raw)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO print_job_events(
		id, job_id, status, message, actor_id, metadata_json, at)
		VALUES (?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?)`,
		NewID("evt"), jobID, status, message, actorID, meta, Now())
	return err
}

type printerScanner interface {
	Scan(dest ...any) error
}

func scanPrinter(row printerScanner) (Printer, error) {
	var p Printer
	var enabled, failureAlerts int
	var operatingDays, protocolConfig string
	err := row.Scan(&p.ID, &p.Name, &p.SiteID, &p.Protocol, &p.Mode, &p.Address,
		&p.DPI, &p.Darkness, &p.Speed, &p.GapMM, &p.OffsetXMM, &p.OffsetYMM,
		&p.MediaType, &enabled, &p.RetryLimit, &p.RetryDelaySeconds,
		&p.AgentID, &p.AgentName, &p.CreatedAt, &p.UpdatedAt, &p.ActiveJobs,
		&p.FolderID, &p.FolderName, &p.OperatingStart, &p.OperatingEnd,
		&operatingDays, &failureAlerts, &p.LastCheckAt, &p.LastCheckStatus,
		&p.LastCheckError, &p.LastOfflineAlertAt, &protocolConfig)
	if err != nil {
		return Printer{}, err
	}
	if protocolConfig != "" {
		_ = json.Unmarshal([]byte(protocolConfig), &p.ProtocolConfig)
	}
	p.Enabled = enabled == 1
	p.FailureAlerts = failureAlerts == 1
	p.OperatingDays = []int{}
	_ = json.Unmarshal([]byte(operatingDays), &p.OperatingDays)
	return p, nil
}

func (s *Store) MarkPrinterCheck(ctx context.Context, id, status, message string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE printers SET last_check_at = ?,
		last_check_status = ?, last_check_error = NULLIF(?, ''),
		last_offline_alert_at = CASE WHEN ? = 'online' THEN NULL ELSE last_offline_alert_at END
		WHERE id = ?`, Now(), status, message, status, id)
	return err
}

func (s *Store) MarkPrinterOfflineAlerted(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE printers SET last_offline_alert_at = ? WHERE id = ?`, Now(), id)
	return err
}

// RecoverInterruptedJobs marks jobs left in "sending" by a crash or restart as
// failed. Server-direct TCP gives no delivery receipt, so callers must reprint
// after inspecting the printer.
func (s *Store) RecoverInterruptedJobs(ctx context.Context) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx,
		`SELECT id FROM print_jobs WHERE status = 'sending' AND COALESCE(agent_id,'') = ''`)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	now := Now()
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE print_jobs SET status = 'failed',
			error = 'interrupted by server restart', completed_at = ? WHERE id = ?`, now, id); err != nil {
			return 0, err
		}
		if err := insertJobEvent(ctx, tx, id, "failed", "Interrupted by server restart", "", nil); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(ids), nil
}

// DeletePrinter soft-deletes a printer so historical jobs keep their printer
// reference and name. The printer disappears from selection and operational UI.
func (s *Store) DeletePrinter(ctx context.Context, id, actorID, ip string) error {
	var name, address string
	err := s.db.QueryRowContext(ctx,
		`SELECT name, address FROM printers WHERE id = ? AND deleted_at IS NULL`, id).Scan(&name, &address)
	if errors.Is(err, sql.ErrNoRows) {
		return sql.ErrNoRows
	}
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE printers SET deleted_at = ?, enabled = 0, updated_at = ? WHERE id = ? AND deleted_at IS NULL`,
		Now(), Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "printer.deleted",
		ResourceType: "printer", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": name, "address": address},
	}); err != nil {
		return err
	}
	return tx.Commit()
}
