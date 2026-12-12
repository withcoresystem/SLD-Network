package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	sched "github.com/withcoresystem/sld-network/internal/server/schedule"
)

type PrintSchedule struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	TemplateID      string            `json:"templateId"`
	TemplateName    string            `json:"templateName,omitempty"`
	TemplateVersion int               `json:"templateVersion"`
	PrinterID       string            `json:"printerId"`
	PrinterName     string            `json:"printerName,omitempty"`
	ProfileID       string            `json:"profileId,omitempty"`
	ProfileName     string            `json:"profileName,omitempty"`
	ConnectorID     string            `json:"connectorId,omitempty"`
	ConnectorName   string            `json:"connectorName,omitempty"`
	Query           string            `json:"query,omitempty"`
	Params          map[string]string `json:"params,omitempty"`
	RowLimit        int               `json:"rowLimit"`
	Copies          int               `json:"copies"`
	ScheduleType    string            `json:"scheduleType"`
	TimeOfDay       string            `json:"timeOfDay"`
	Weekdays        []int             `json:"weekdays"`
	IntervalMinutes int               `json:"intervalMinutes"`
	Timezone        string            `json:"timezone"`
	Enabled         bool              `json:"enabled"`
	NextRunAt       string            `json:"nextRunAt,omitempty"`
	LastRunAt       string            `json:"lastRunAt,omitempty"`
	LastStatus      string            `json:"lastStatus,omitempty"`
	LastError       string            `json:"lastError,omitempty"`
	CreatedBy       string            `json:"createdBy,omitempty"`
	CreatedAt       string            `json:"createdAt"`
	UpdatedAt       string            `json:"updatedAt"`
}

type PrintScheduleInput struct {
	Name            string            `json:"name"`
	TemplateID      string            `json:"templateId"`
	TemplateVersion int               `json:"templateVersion"`
	PrinterID       string            `json:"printerId"`
	ProfileID       string            `json:"profileId"`
	ConnectorID     string            `json:"connectorId"`
	Query           string            `json:"query"`
	Params          map[string]string `json:"params"`
	RowLimit        int               `json:"rowLimit"`
	Copies          int               `json:"copies"`
	ScheduleType    string            `json:"scheduleType"`
	TimeOfDay       string            `json:"timeOfDay"`
	Weekdays        []int             `json:"weekdays"`
	IntervalMinutes int               `json:"intervalMinutes"`
	Timezone        string            `json:"timezone"`
	Enabled         bool              `json:"enabled"`
}

func specOf(s PrintSchedule) sched.Spec {
	return sched.Spec{
		Type: s.ScheduleType, TimeOfDay: s.TimeOfDay, Weekdays: s.Weekdays,
		IntervalMinutes: s.IntervalMinutes, Timezone: s.Timezone,
	}
}

func (s *Store) validateScheduleInput(ctx context.Context, in PrintScheduleInput) (PrintScheduleInput, sched.Spec, error) {
	in.Name = trimSpace(in.Name)
	if in.Name == "" {
		return in, sched.Spec{}, fmt.Errorf("schedule name is required")
	}
	in.ProfileID = strings.TrimSpace(in.ProfileID)
	if in.ProfileID != "" {
		profile, err := s.GetPrintProfile(ctx, in.ProfileID)
		if err != nil {
			return in, sched.Spec{}, fmt.Errorf("print profile not found")
		}
		if !profile.Enabled {
			return in, sched.Spec{}, fmt.Errorf("print profile is disabled")
		}
		in.TemplateID = profile.TemplateID
		in.TemplateVersion = profile.TemplateVersion
		in.PrinterID = profile.PrinterID
		in.ConnectorID = profile.ConnectorID
		in.Query = profile.Query
		in.Params = profile.Params
		in.RowLimit = profile.RowLimit
		in.Copies = profile.Copies
	}
	if in.Copies < 1 || in.Copies > 99 {
		return in, sched.Spec{}, fmt.Errorf("copies must be between 1 and 99")
	}
	in.ConnectorID = strings.TrimSpace(in.ConnectorID)
	in.Query = strings.TrimSpace(in.Query)
	if in.ConnectorID == "" && in.Query != "" {
		return in, sched.Spec{}, fmt.Errorf("connector is required when a schedule query is set")
	}
	if in.ConnectorID != "" {
		if _, err := s.GetConnector(ctx, in.ConnectorID); err != nil {
			return in, sched.Spec{}, fmt.Errorf("connector not found")
		}
	}
	if in.RowLimit == 0 {
		in.RowLimit = 100
	}
	if in.RowLimit < 1 || in.RowLimit > 5000 {
		return in, sched.Spec{}, fmt.Errorf("row limit must be between 1 and 5000")
	}
	spec, err := sched.Normalize(sched.Spec{
		Type: in.ScheduleType, TimeOfDay: in.TimeOfDay, Weekdays: in.Weekdays,
		IntervalMinutes: in.IntervalMinutes, Timezone: in.Timezone,
	})
	if err != nil {
		return in, spec, err
	}
	in.ScheduleType = spec.Type
	in.TimeOfDay = spec.TimeOfDay
	in.Weekdays = spec.Weekdays
	in.IntervalMinutes = spec.IntervalMinutes
	in.Timezone = spec.Timezone

	tpl, err := s.GetTemplate(ctx, in.TemplateID, "")
	if err != nil {
		return in, spec, fmt.Errorf("template not found")
	}
	if in.TemplateVersion < 0 {
		return in, spec, fmt.Errorf("template version must be 0 (latest) or positive")
	}
	if in.TemplateVersion == 0 {
		if tpl.LatestVersion < 1 {
			return in, spec, fmt.Errorf("template has no published version")
		}
	} else if _, err := s.GetTemplateVersion(ctx, in.TemplateID, in.TemplateVersion); err != nil {
		return in, spec, fmt.Errorf("template version %d not found", in.TemplateVersion)
	}
	printer, err := s.GetPrinter(ctx, in.PrinterID)
	if err != nil {
		return in, spec, fmt.Errorf("printer not found")
	}
	if !printer.Enabled {
		return in, spec, fmt.Errorf("printer is disabled")
	}
	return in, spec, nil
}

func (s *Store) CreatePrintSchedule(ctx context.Context, in PrintScheduleInput, actorID, ip string) (PrintSchedule, error) {
	in, spec, err := s.validateScheduleInput(ctx, in)
	if err != nil {
		return PrintSchedule{}, err
	}
	next, err := sched.Next(NowTime(), spec)
	if err != nil {
		return PrintSchedule{}, err
	}
	weekdays, err := json.Marshal(in.Weekdays)
	if err != nil {
		return PrintSchedule{}, err
	}
	params, err := json.Marshal(in.Params)
	if err != nil {
		return PrintSchedule{}, err
	}
	id := NewID("sch")
	now := Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PrintSchedule{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO print_schedules(
		id, name, template_id, template_version, printer_id, profile_id, connector_id,
		query_text, params_json, row_limit, copies, schedule_type,
		time_of_day, weekdays_json, interval_minutes, timezone, enabled,
		next_run_at, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?)`,
		id, in.Name, in.TemplateID, in.TemplateVersion, in.PrinterID, in.ProfileID,
		in.ConnectorID, in.Query, string(params), in.RowLimit, in.Copies,
		in.ScheduleType, in.TimeOfDay, string(weekdays), in.IntervalMinutes, in.Timezone,
		boolInt(in.Enabled), timeText(next), actorID, now, now); err != nil {
		return PrintSchedule{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "schedule.created",
		ResourceType: "print_schedule", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": in.Name, "template": in.TemplateID, "printer": in.PrinterID},
	}); err != nil {
		return PrintSchedule{}, err
	}
	if err := tx.Commit(); err != nil {
		return PrintSchedule{}, err
	}
	return s.GetPrintSchedule(ctx, id)
}

func (s *Store) ListPrintSchedulesScoped(ctx context.Context, printerIDs []string, restricted bool) ([]PrintSchedule, error) {
	where := ""
	args := []any{}
	if restricted {
		if len(printerIDs) == 0 {
			return []PrintSchedule{}, nil
		}
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(printerIDs)), ",")
		where = " WHERE s.printer_id IN (" + placeholders + ")"
		for _, id := range printerIDs {
			args = append(args, id)
		}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT s.id, s.name, s.template_id, COALESCE(t.name,''),
		s.template_version, s.printer_id, COALESCE(p.name,''), COALESCE(s.profile_id,''),
		COALESCE(pr.name,''), COALESCE(s.connector_id,''), COALESCE(c.name,''), COALESCE(s.query_text,''), COALESCE(s.params_json,'{}'), s.row_limit,
		s.copies, s.schedule_type,
		s.time_of_day, s.weekdays_json, s.interval_minutes, s.timezone, s.enabled,
		COALESCE(s.next_run_at,''), COALESCE(s.last_run_at,''), COALESCE(s.last_status,''),
		COALESCE(s.last_error,''), COALESCE(s.created_by,''), s.created_at, s.updated_at
		FROM print_schedules s
		LEFT JOIN templates t ON t.id = s.template_id
		LEFT JOIN printers p ON p.id = s.printer_id
		LEFT JOIN print_profiles pr ON pr.id = s.profile_id
		LEFT JOIN connectors c ON c.id = s.connector_id`+where+`
		ORDER BY s.enabled DESC, s.next_run_at, s.name COLLATE NOCASE`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PrintSchedule{}
	for rows.Next() {
		item, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetPrintSchedule(ctx context.Context, id string) (PrintSchedule, error) {
	row := s.db.QueryRowContext(ctx, `SELECT s.id, s.name, s.template_id, COALESCE(t.name,''),
		s.template_version, s.printer_id, COALESCE(p.name,''), COALESCE(s.profile_id,''),
		COALESCE(pr.name,''), COALESCE(s.connector_id,''), COALESCE(c.name,''), COALESCE(s.query_text,''), COALESCE(s.params_json,'{}'), s.row_limit,
		s.copies, s.schedule_type,
		s.time_of_day, s.weekdays_json, s.interval_minutes, s.timezone, s.enabled,
		COALESCE(s.next_run_at,''), COALESCE(s.last_run_at,''), COALESCE(s.last_status,''),
		COALESCE(s.last_error,''), COALESCE(s.created_by,''), s.created_at, s.updated_at
		FROM print_schedules s
		LEFT JOIN templates t ON t.id = s.template_id
		LEFT JOIN printers p ON p.id = s.printer_id
		LEFT JOIN print_profiles pr ON pr.id = s.profile_id
		LEFT JOIN connectors c ON c.id = s.connector_id
		WHERE s.id = ?`, id)
	return scanSchedule(row)
}

func (s *Store) UpdatePrintSchedule(ctx context.Context, id string, in PrintScheduleInput, actorID, ip string) (PrintSchedule, error) {
	in, spec, err := s.validateScheduleInput(ctx, in)
	if err != nil {
		return PrintSchedule{}, err
	}
	next, err := sched.Next(NowTime(), spec)
	if err != nil {
		return PrintSchedule{}, err
	}
	weekdays, err := json.Marshal(in.Weekdays)
	if err != nil {
		return PrintSchedule{}, err
	}
	params, err := json.Marshal(in.Params)
	if err != nil {
		return PrintSchedule{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PrintSchedule{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE print_schedules SET name = ?, template_id = ?,
		template_version = ?, printer_id = ?, profile_id = ?, connector_id = ?, query_text = ?,
		params_json = ?, row_limit = ?, copies = ?, schedule_type = ?, time_of_day = ?,
		weekdays_json = ?, interval_minutes = ?, timezone = ?, enabled = ?, next_run_at = ?,
		updated_at = ? WHERE id = ?`,
		in.Name, in.TemplateID, in.TemplateVersion, in.PrinterID, in.ProfileID,
		in.ConnectorID, in.Query, string(params), in.RowLimit, in.Copies, in.ScheduleType,
		in.TimeOfDay, string(weekdays), in.IntervalMinutes, in.Timezone, boolInt(in.Enabled),
		timeText(next), Now(), id)
	if err != nil {
		return PrintSchedule{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return PrintSchedule{}, sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "schedule.updated",
		ResourceType: "print_schedule", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": in.Name, "enabled": in.Enabled},
	}); err != nil {
		return PrintSchedule{}, err
	}
	if err := tx.Commit(); err != nil {
		return PrintSchedule{}, err
	}
	return s.GetPrintSchedule(ctx, id)
}

func (s *Store) DeletePrintSchedule(ctx context.Context, id, actorID, ip string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM print_schedules WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "schedule.deleted",
		ResourceType: "print_schedule", ResourceID: id, SourceIP: ip,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetPrintScheduleEnabled(ctx context.Context, id string, enabled bool, actorID, ip string) (PrintSchedule, error) {
	current, err := s.GetPrintSchedule(ctx, id)
	if err != nil {
		return PrintSchedule{}, err
	}
	var next string
	if enabled {
		nextTime, err := sched.Next(NowTime(), specOf(current))
		if err != nil {
			return PrintSchedule{}, err
		}
		next = timeText(nextTime)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PrintSchedule{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE print_schedules SET enabled = ?,
		next_run_at = NULLIF(?, ''), updated_at = ? WHERE id = ?`,
		boolInt(enabled), next, Now(), id); err != nil {
		return PrintSchedule{}, err
	}
	action := "schedule.disabled"
	if enabled {
		action = "schedule.enabled"
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: action,
		ResourceType: "print_schedule", ResourceID: id, SourceIP: ip,
	}); err != nil {
		return PrintSchedule{}, err
	}
	if err := tx.Commit(); err != nil {
		return PrintSchedule{}, err
	}
	return s.GetPrintSchedule(ctx, id)
}

func (s *Store) DuePrintSchedules(ctx context.Context, now time.Time) ([]PrintSchedule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT s.id, s.name, s.template_id, COALESCE(t.name,''),
		s.template_version, s.printer_id, COALESCE(p.name,''), COALESCE(s.profile_id,''),
		COALESCE(pr.name,''), COALESCE(s.connector_id,''), COALESCE(c.name,''), COALESCE(s.query_text,''), COALESCE(s.params_json,'{}'), s.row_limit,
		s.copies, s.schedule_type,
		s.time_of_day, s.weekdays_json, s.interval_minutes, s.timezone, s.enabled,
		COALESCE(s.next_run_at,''), COALESCE(s.last_run_at,''), COALESCE(s.last_status,''),
		COALESCE(s.last_error,''), COALESCE(s.created_by,''), s.created_at, s.updated_at
		FROM print_schedules s
		LEFT JOIN templates t ON t.id = s.template_id
		LEFT JOIN printers p ON p.id = s.printer_id
		LEFT JOIN print_profiles pr ON pr.id = s.profile_id
		LEFT JOIN connectors c ON c.id = s.connector_id
		WHERE s.enabled = 1 AND s.next_run_at IS NOT NULL AND julianday(s.next_run_at) <= julianday(?)
		ORDER BY s.next_run_at LIMIT 50`, timeText(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PrintSchedule{}
	for rows.Next() {
		item, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// AdvancePrintSchedule records the scheduler result and moves the next run.
func (s *Store) AdvancePrintSchedule(ctx context.Context, id, nextRunAt, status, errMessage, actorID, ip string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := Now()
	if _, err := tx.ExecContext(ctx, `UPDATE print_schedules SET next_run_at = NULLIF(?, ''),
		last_run_at = ?, last_status = ?, last_error = NULLIF(?, ''), updated_at = ? WHERE id = ?`,
		nextRunAt, now, status, errMessage, now, id); err != nil {
		return err
	}
	if status == "failed" {
		if err := s.WriteAudit(ctx, tx, AuditEvent{
			ActorType: actorType(actorID), ActorID: actorID, Action: "schedule.failed",
			ResourceType: "print_schedule", ResourceID: id, SourceIP: ip,
			Metadata: map[string]any{"error": errMessage},
		}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MarkPrintScheduleQueued records a connector-backed schedule run after its
// batch has been created.
func (s *Store) MarkPrintScheduleQueued(ctx context.Context, id string, nextRunAt *time.Time, actorID, ip string, metadata map[string]any) error {
	now := Now()
	var nextText any
	if nextRunAt != nil {
		nextText = timeText(*nextRunAt)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE print_schedules SET last_run_at = ?,
		last_status = 'queued', last_error = NULL, next_run_at = COALESCE(?, next_run_at),
		updated_at = ? WHERE id = ?`, now, nextText, now, id); err != nil {
		return err
	}
	action := "schedule.fired"
	if actorID != "" {
		action = "schedule.run_now"
	}
	if metadata == nil {
		metadata = map[string]any{}
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: action,
		ResourceType: "print_schedule", ResourceID: id, SourceIP: ip, Metadata: metadata,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// FirePrintSchedule queues one print job for a schedule. When nextRunAt is
// non-nil the schedule advances in the same transaction, making scheduler
// firing crash-safe.
func (s *Store) FirePrintSchedule(ctx context.Context, id string, nextRunAt *time.Time, runNow bool, actorID, ip string) (PrintJob, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PrintJob{}, err
	}
	defer tx.Rollback()

	var sch PrintSchedule
	var weekdays string
	var enabled int
	if err := tx.QueryRowContext(ctx, `SELECT s.id, s.name, s.template_id, s.template_version,
		s.printer_id, s.profile_id, s.connector_id, s.copies, s.schedule_type, s.time_of_day,
		s.weekdays_json, s.interval_minutes, s.timezone, s.enabled
		FROM print_schedules s WHERE s.id = ?`, id).
		Scan(&sch.ID, &sch.Name, &sch.TemplateID, &sch.TemplateVersion, &sch.PrinterID,
			&sch.ProfileID, &sch.ConnectorID, &sch.Copies, &sch.ScheduleType, &sch.TimeOfDay,
			&weekdays, &sch.IntervalMinutes, &sch.Timezone, &enabled); err != nil {
		return PrintJob{}, err
	}
	sch.Enabled = enabled == 1
	if sch.ProfileID != "" {
		return PrintJob{}, fmt.Errorf("schedule uses a print profile")
	}
	if sch.ConnectorID != "" {
		return PrintJob{}, fmt.Errorf("schedule uses a connector data source")
	}
	if !sch.Enabled && !runNow {
		return PrintJob{}, fmt.Errorf("schedule is disabled")
	}
	_ = json.Unmarshal([]byte(weekdays), &sch.Weekdays)

	var latest int
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT latest_version, status FROM templates WHERE id = ?`,
		sch.TemplateID).Scan(&latest, &status); err != nil {
		return PrintJob{}, fmt.Errorf("template not found")
	}
	if status == "archived" {
		return PrintJob{}, fmt.Errorf("template is archived")
	}
	version := sch.TemplateVersion
	if version < 1 {
		version = latest
	}
	if version < 1 {
		return PrintJob{}, fmt.Errorf("template has no published version")
	}
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM template_versions
		WHERE template_id = ? AND version = ?`, sch.TemplateID, version).Scan(&exists); err != nil {
		return PrintJob{}, err
	}
	if exists == 0 {
		return PrintJob{}, fmt.Errorf("template version %d not found", version)
	}
	var printerEnabled int
	var printerAddress string
	if err := tx.QueryRowContext(ctx, `SELECT enabled, address FROM printers WHERE id = ?`,
		sch.PrinterID).Scan(&printerEnabled, &printerAddress); err != nil {
		return PrintJob{}, fmt.Errorf("printer not found")
	}
	if printerEnabled != 1 {
		return PrintJob{}, fmt.Errorf("printer is disabled")
	}

	now := Now()
	jobID := NewID("job")
	if _, err := tx.ExecContext(ctx, `INSERT INTO print_jobs(
		id, template_id, template_version, printer_id, status, copies, requested_by,
		schedule_id, source, created_at)
		VALUES (?, ?, ?, ?, 'queued', ?, NULLIF(?, ''), ?, 'schedule', ?)`,
		jobID, sch.TemplateID, version, sch.PrinterID, sch.Copies, actorID, id, now); err != nil {
		return PrintJob{}, err
	}
	message := "Scheduled job queued"
	if runNow {
		message = "Manual schedule run queued"
	}
	if err := insertJobEvent(ctx, tx, jobID, "queued", message, actorID, nil); err != nil {
		return PrintJob{}, err
	}
	var nextText any
	if nextRunAt != nil {
		nextText = timeText(*nextRunAt)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE print_schedules SET last_run_at = ?,
		last_status = 'queued', last_error = NULL, next_run_at = COALESCE(?, next_run_at),
		updated_at = ? WHERE id = ?`, now, nextText, now, id); err != nil {
		return PrintJob{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "print.queued",
		ResourceType: "print_job", ResourceID: jobID, SourceIP: ip,
		Metadata: map[string]any{"template": sch.TemplateID, "version": version,
			"printer": sch.PrinterID, "copies": sch.Copies, "schedule": id},
	}); err != nil {
		return PrintJob{}, err
	}
	action := "schedule.fired"
	if runNow {
		action = "schedule.run_now"
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: action,
		ResourceType: "print_schedule", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"job": jobID, "printer": sch.PrinterID, "address": printerAddress},
	}); err != nil {
		return PrintJob{}, err
	}
	if err := tx.Commit(); err != nil {
		return PrintJob{}, err
	}
	return s.GetPrintJob(ctx, jobID)
}

func scanSchedule(row printerScanner) (PrintSchedule, error) {
	var item PrintSchedule
	var weekdays, params string
	var enabled int
	if err := row.Scan(&item.ID, &item.Name, &item.TemplateID, &item.TemplateName,
		&item.TemplateVersion, &item.PrinterID, &item.PrinterName, &item.ProfileID,
		&item.ProfileName, &item.ConnectorID, &item.ConnectorName, &item.Query, &params,
		&item.RowLimit, &item.Copies,
		&item.ScheduleType, &item.TimeOfDay, &weekdays, &item.IntervalMinutes,
		&item.Timezone, &enabled, &item.NextRunAt, &item.LastRunAt, &item.LastStatus,
		&item.LastError, &item.CreatedBy, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return PrintSchedule{}, err
	}
	item.Enabled = enabled == 1
	if params != "" {
		_ = json.Unmarshal([]byte(params), &item.Params)
	}
	if weekdays != "" {
		_ = json.Unmarshal([]byte(weekdays), &item.Weekdays)
	}
	return item, nil
}

func timeText(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func trimSpace(value string) string {
	return strings.TrimSpace(value)
}
