package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type Agent struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	SiteID             string `json:"siteId,omitempty"`
	Platform           string `json:"platform,omitempty"`
	Hostname           string `json:"hostname,omitempty"`
	Version            string `json:"version,omitempty"`
	Status             string `json:"status"`
	TokenPrefix        string `json:"tokenPrefix"`
	LastSeenAt         string `json:"lastSeenAt,omitempty"`
	CreatedBy          string `json:"createdBy,omitempty"`
	CreatedAt          string `json:"createdAt"`
	UpdatedAt          string `json:"updatedAt"`
	RevokedAt          string `json:"revokedAt,omitempty"`
	PrinterCount       int    `json:"printerCount,omitempty"`
	FolderID           string `json:"folderId,omitempty"`
	FolderName         string `json:"folderName,omitempty"`
	OperatingStart     string `json:"operatingStart,omitempty"`
	OperatingEnd       string `json:"operatingEnd,omitempty"`
	OperatingDays      []int  `json:"operatingDays,omitempty"`
	OfflineAlerts      bool   `json:"offlineAlerts"`
	HeartbeatSeconds   int    `json:"heartbeatSeconds"`
	LastOfflineAlertAt string `json:"lastOfflineAlertAt,omitempty"`
}

type CreateAgentInput struct {
	Name             string `json:"name"`
	SiteID           string `json:"siteId"`
	Platform         string `json:"platform"`
	FolderID         string `json:"folderId"`
	OperatingStart   string `json:"operatingStart"`
	OperatingEnd     string `json:"operatingEnd"`
	OperatingDays    []int  `json:"operatingDays"`
	OfflineAlerts    *bool  `json:"offlineAlerts"`
	HeartbeatSeconds int    `json:"heartbeatSeconds"`
}

func (s *Store) CreateAgent(ctx context.Context, in CreateAgentInput, actorID, ip string) (Agent, string, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Agent{}, "", fmt.Errorf("agent name is required")
	}
	token, err := RandomToken(32)
	if err != nil {
		return Agent{}, "", err
	}
	id := NewID("agt")
	now := Now()
	prefix := token
	if len(prefix) > 8 {
		prefix = prefix[:8]
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Agent{}, "", err
	}
	defer tx.Rollback()
	daysJSON, _ := json.Marshal(normalizeOperatingDays(in.OperatingDays))
	offlineAlerts := true
	if in.OfflineAlerts != nil {
		offlineAlerts = *in.OfflineAlerts
	}
	heartbeatSeconds := in.HeartbeatSeconds
	if heartbeatSeconds < 5 || heartbeatSeconds > 300 {
		heartbeatSeconds = 15
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO agents(
		id, name, site_id, platform, folder_id, operating_start, operating_end,
		operating_days, offline_alerts, heartbeat_seconds, status, token_hash, token_prefix, created_by, created_at, updated_at)
		VALUES (?, ?, NULLIF(?, ''), ?, NULLIF(?, ''), ?, ?, ?, ?, ?, 'enrolled', ?, ?, NULLIF(?, ''), ?, ?)`,
		id, name, in.SiteID, strings.TrimSpace(in.Platform), strings.TrimSpace(in.FolderID),
		strings.TrimSpace(in.OperatingStart), strings.TrimSpace(in.OperatingEnd),
		string(daysJSON), boolInt(offlineAlerts), heartbeatSeconds, HashToken(token), prefix, actorID, now, now); err != nil {
		return Agent{}, "", err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "agent.created",
		ResourceType: "agent", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": name, "site": in.SiteID, "platform": in.Platform},
	}); err != nil {
		return Agent{}, "", err
	}
	if err := tx.Commit(); err != nil {
		return Agent{}, "", err
	}
	agent, err := s.GetAgent(ctx, id)
	return agent, token, err
}

func (s *Store) ListAgents(ctx context.Context) ([]Agent, error) {
	return s.ListAgentsScoped(ctx, nil, false)
}

// ListAgentsScoped lists agents, optionally restricted to department folders.
func (s *Store) ListAgentsScoped(ctx context.Context, folderIDs []string, restricted bool) ([]Agent, error) {
	where := ""
	args := []any{}
	if restricted {
		if len(folderIDs) == 0 {
			return []Agent{}, nil
		}
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(folderIDs)), ",")
		where = " WHERE a.folder_id IN (" + placeholders + ")"
		for _, id := range folderIDs {
			args = append(args, id)
		}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT a.id, a.name, COALESCE(a.site_id,''),
		COALESCE(a.platform,''), COALESCE(a.hostname,''), COALESCE(a.version,''),
		CASE WHEN a.status = 'revoked' THEN 'revoked'
		     WHEN a.last_seen_at IS NULL THEN 'enrolled'
		     WHEN julianday(a.last_seen_at) < julianday('now', '-' || MAX(120, a.heartbeat_seconds * 3) || ' seconds') THEN 'offline'
		     ELSE 'online' END,
		a.token_prefix, COALESCE(a.last_seen_at,''), COALESCE(a.created_by,''),
		a.created_at, a.updated_at, COALESCE(a.revoked_at,''),
		(SELECT COUNT(*) FROM printers p WHERE p.agent_id = a.id),
		COALESCE(a.folder_id,''), COALESCE(f.name,''), a.operating_start, a.operating_end,
		a.operating_days, a.offline_alerts, a.heartbeat_seconds,
		COALESCE(a.last_offline_alert_at,'')
		FROM agents a LEFT JOIN template_folders f ON f.id = a.folder_id`+where+`
		ORDER BY a.name COLLATE NOCASE`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Agent{}
	for rows.Next() {
		item, err := scanAgent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetAgent(ctx context.Context, id string) (Agent, error) {
	row := s.db.QueryRowContext(ctx, `SELECT a.id, a.name, COALESCE(a.site_id,''),
		COALESCE(a.platform,''), COALESCE(a.hostname,''), COALESCE(a.version,''),
		CASE WHEN a.status = 'revoked' THEN 'revoked'
		     WHEN a.last_seen_at IS NULL THEN 'enrolled'
		     WHEN julianday(a.last_seen_at) < julianday('now', '-' || MAX(120, a.heartbeat_seconds * 3) || ' seconds') THEN 'offline'
		     ELSE 'online' END,
		a.token_prefix, COALESCE(a.last_seen_at,''), COALESCE(a.created_by,''),
		a.created_at, a.updated_at, COALESCE(a.revoked_at,''),
		(SELECT COUNT(*) FROM printers p WHERE p.agent_id = a.id),
		COALESCE(a.folder_id,''), COALESCE(f.name,''), a.operating_start, a.operating_end,
		a.operating_days, a.offline_alerts, a.heartbeat_seconds,
		COALESCE(a.last_offline_alert_at,'')
		FROM agents a LEFT JOIN template_folders f ON f.id = a.folder_id
		WHERE a.id = ?`, id)
	return scanAgent(row)
}

func (s *Store) GetAgentByToken(ctx context.Context, token string) (Agent, error) {
	row := s.db.QueryRowContext(ctx, `SELECT a.id, a.name, COALESCE(a.site_id,''),
		COALESCE(a.platform,''), COALESCE(a.hostname,''), COALESCE(a.version,''),
		CASE WHEN a.status = 'revoked' THEN 'revoked'
		     WHEN a.last_seen_at IS NULL THEN 'enrolled'
		     WHEN julianday(a.last_seen_at) < julianday('now', '-' || MAX(120, a.heartbeat_seconds * 3) || ' seconds') THEN 'offline'
		     ELSE 'online' END,
		a.token_prefix, COALESCE(a.last_seen_at,''), COALESCE(a.created_by,''),
		a.created_at, a.updated_at, COALESCE(a.revoked_at,''),
		(SELECT COUNT(*) FROM printers p WHERE p.agent_id = a.id),
		COALESCE(a.folder_id,''), COALESCE(f.name,''), a.operating_start, a.operating_end,
		a.operating_days, a.offline_alerts, a.heartbeat_seconds,
		COALESCE(a.last_offline_alert_at,'')
		FROM agents a LEFT JOIN template_folders f ON f.id = a.folder_id
		WHERE a.token_hash = ?`, HashToken(token))
	return scanAgent(row)
}

func (s *Store) UpdateAgent(ctx context.Context, id string, in CreateAgentInput, actorID, ip string) (Agent, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Agent{}, fmt.Errorf("agent name is required")
	}
	daysJSON, _ := json.Marshal(normalizeOperatingDays(in.OperatingDays))
	offlineAlerts := true
	if in.OfflineAlerts != nil {
		offlineAlerts = *in.OfflineAlerts
	}
	heartbeatSeconds := in.HeartbeatSeconds
	if heartbeatSeconds < 5 || heartbeatSeconds > 300 {
		heartbeatSeconds = 15
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Agent{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE agents SET name = ?, site_id = NULLIF(?, ''),
		platform = ?, folder_id = NULLIF(?, ''), operating_start = ?, operating_end = ?,
		operating_days = ?, offline_alerts = ?, heartbeat_seconds = ?, updated_at = ? WHERE id = ?`,
		name, in.SiteID, strings.TrimSpace(in.Platform), strings.TrimSpace(in.FolderID),
		strings.TrimSpace(in.OperatingStart), strings.TrimSpace(in.OperatingEnd),
		string(daysJSON), boolInt(offlineAlerts), heartbeatSeconds, Now(), id)
	if err != nil {
		return Agent{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Agent{}, sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "agent.updated",
		ResourceType: "agent", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": name, "folder": in.FolderID, "offlineAlerts": offlineAlerts},
	}); err != nil {
		return Agent{}, err
	}
	if err := tx.Commit(); err != nil {
		return Agent{}, err
	}
	return s.GetAgent(ctx, id)
}

func (s *Store) MarkAgentOfflineAlerted(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE agents SET last_offline_alert_at = ?, updated_at = ? WHERE id = ? AND status != 'revoked'`,
		Now(), Now(), id)
	return err
}

func (s *Store) HeartbeatAgent(ctx context.Context, id, platform, hostname, version string, heartbeatSeconds int) (Agent, error) {
	now := Now()
	if heartbeatSeconds < 5 || heartbeatSeconds > 300 {
		heartbeatSeconds = 0
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE agents SET status = 'online',
		platform = NULLIF(?, ''), hostname = NULLIF(?, ''), version = NULLIF(?, ''),
		heartbeat_seconds = CASE WHEN ? > 0 THEN ? ELSE heartbeat_seconds END,
		last_seen_at = ?, last_offline_alert_at = NULL, updated_at = ?
		WHERE id = ? AND status != 'revoked'`,
		platform, hostname, version, heartbeatSeconds, heartbeatSeconds, now, now, id); err != nil {
		return Agent{}, err
	}
	return s.GetAgent(ctx, id)
}

func (s *Store) RevokeAgent(ctx context.Context, id, actorID, ip string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := Now()
	res, err := tx.ExecContext(ctx, `UPDATE agents SET status = 'revoked', revoked_at = ?,
		updated_at = ? WHERE id = ? AND status != 'revoked'`, now, now, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	// Disable assigned printers and fail queued jobs so the queue cannot stall.
	rows, err := tx.QueryContext(ctx, `SELECT j.id, COALESCE(j.batch_id,'')
		FROM print_jobs j JOIN printers p ON p.id = j.printer_id
		WHERE p.agent_id = ? AND j.status = 'queued'`, id)
	if err != nil {
		return err
	}
	type queued struct{ id, batch string }
	var queuedJobs []queued
	for rows.Next() {
		var item queued
		if err := rows.Scan(&item.id, &item.batch); err != nil {
			rows.Close()
			return err
		}
		queuedJobs = append(queuedJobs, item)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	batches := map[string]bool{}
	for _, item := range queuedJobs {
		if _, err := tx.ExecContext(ctx, `UPDATE print_jobs SET status = 'failed',
			error = 'agent revoked', completed_at = ? WHERE id = ?`, now, item.id); err != nil {
			return err
		}
		if err := insertJobEvent(ctx, tx, item.id, "failed", "Agent revoked", actorID, nil); err != nil {
			return err
		}
		if item.batch != "" {
			batches[item.batch] = true
		}
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE printers SET enabled = 0, updated_at = ? WHERE agent_id = ?`, now, id); err != nil {
		return err
	}
	for batchID := range batches {
		if err := refreshBatchTx(ctx, tx, batchID); err != nil {
			return err
		}
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "agent.revoked",
		ResourceType: "agent", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"failedQueuedJobs": len(queuedJobs)},
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// ClaimAgentJob leases the oldest queued job for one of the agent's printers.
func (s *Store) ClaimAgentJob(ctx context.Context, agentID string) (PrintJob, Printer, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PrintJob{}, Printer{}, false, err
	}
	defer tx.Rollback()
	now := NowTime()
	var jobID string
	err = tx.QueryRowContext(ctx, `SELECT j.id FROM print_jobs j
		JOIN printers p ON p.id = j.printer_id
		WHERE j.status = 'queued' AND p.agent_id = ? AND p.enabled = 1
		  AND (j.next_attempt_at IS NULL OR julianday(j.next_attempt_at) <= julianday(?))
		ORDER BY j.created_at, j.rowid LIMIT 1`, agentID, timeText(now)).Scan(&jobID)
	if err == sql.ErrNoRows {
		return PrintJob{}, Printer{}, false, nil
	}
	if err != nil {
		return PrintJob{}, Printer{}, false, err
	}
	lease := timeText(now.Add(5 * time.Minute))
	res, err := tx.ExecContext(ctx, `UPDATE print_jobs SET status = 'sending',
		agent_id = ?, lease_until = ?, attempts = attempts + 1, next_attempt_at = NULL,
		started_at = ? WHERE id = ? AND status = 'queued'`, agentID, lease, Now(), jobID)
	if err != nil {
		return PrintJob{}, Printer{}, false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return PrintJob{}, Printer{}, false, nil
	}
	var batchID, printerID string
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(batch_id,''), printer_id FROM print_jobs WHERE id = ?`, jobID).
		Scan(&batchID, &printerID); err != nil {
		return PrintJob{}, Printer{}, false, err
	}
	if batchID != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE print_batches SET status = 'running',
			started_at = COALESCE(started_at, ?) WHERE id = ?`, Now(), batchID); err != nil {
			return PrintJob{}, Printer{}, false, err
		}
	}
	if err := insertJobEvent(ctx, tx, jobID, "sending", "Claimed by agent", "", nil); err != nil {
		return PrintJob{}, Printer{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return PrintJob{}, Printer{}, false, err
	}
	job, err := s.GetPrintJob(ctx, jobID)
	if err != nil {
		return PrintJob{}, Printer{}, false, err
	}
	printer, err := s.GetPrinter(ctx, printerID)
	return job, printer, true, err
}

func (s *Store) AckAgentJob(ctx context.Context, agentID, jobID, status string, bytes int, sha, message, ip string) error {
	var jobAgent, current string
	if err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(agent_id,''), status FROM print_jobs WHERE id = ?`, jobID).
		Scan(&jobAgent, &current); err != nil {
		return err
	}
	if jobAgent != agentID {
		return fmt.Errorf("job is not assigned to this agent")
	}
	switch status {
	case "sent", "failed":
		return s.FinishPrintJob(ctx, jobID, status, bytes, sha, message, "", ip)
	case "uncertain":
		return s.MarkJobUncertain(ctx, jobID, agentID, message, ip)
	default:
		return fmt.Errorf("unsupported ack status %q", status)
	}
}

func (s *Store) MarkJobUncertain(ctx context.Context, jobID, agentID, message, ip string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var batchID, scheduleID string
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(batch_id,''), COALESCE(schedule_id,'')
		FROM print_jobs WHERE id = ? AND status = 'sending'
		  AND (agent_id = ? OR ? = '')`, jobID, agentID, agentID).
		Scan(&batchID, &scheduleID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE print_jobs SET status = 'uncertain',
		error = NULLIF(?, ''), lease_until = NULL, completed_at = ?
		WHERE id = ?`, message, Now(), jobID); err != nil {
		return err
	}
	if err := insertJobEvent(ctx, tx, jobID, "uncertain", message, "", nil); err != nil {
		return err
	}
	if scheduleID != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE print_schedules SET last_status = 'uncertain',
			last_error = NULLIF(?, ''), updated_at = ? WHERE id = ?`, message, Now(), scheduleID); err != nil {
			return err
		}
	}
	if batchID != "" {
		if err := refreshBatchTx(ctx, tx, batchID); err != nil {
			return err
		}
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(agentID), ActorID: agentID, Action: "print.uncertain",
		ResourceType: "print_job", ResourceID: jobID, SourceIP: ip,
		Metadata: map[string]any{"message": message},
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// ExpireAgentLeases marks jobs whose agent stopped responding as uncertain.
func (s *Store) ExpireAgentLeases(ctx context.Context) (int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, COALESCE(agent_id,'') FROM print_jobs
		WHERE status = 'sending' AND agent_id IS NOT NULL AND lease_until IS NOT NULL
		  AND julianday(lease_until) < julianday(?)`, timeText(NowTime()))
	if err != nil {
		return 0, err
	}
	type expired struct{ id, agent string }
	var list []expired
	for rows.Next() {
		var item expired
		if err := rows.Scan(&item.id, &item.agent); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, item)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	count := 0
	for _, item := range list {
		if err := s.MarkJobUncertain(ctx, item.id, item.agent, "agent lease expired", ""); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func scanAgent(row printerScanner) (Agent, error) {
	var item Agent
	var operatingDays string
	var offlineAlerts int
	if err := row.Scan(&item.ID, &item.Name, &item.SiteID, &item.Platform, &item.Hostname,
		&item.Version, &item.Status, &item.TokenPrefix, &item.LastSeenAt, &item.CreatedBy,
		&item.CreatedAt, &item.UpdatedAt, &item.RevokedAt, &item.PrinterCount,
		&item.FolderID, &item.FolderName, &item.OperatingStart, &item.OperatingEnd,
		&operatingDays, &offlineAlerts, &item.HeartbeatSeconds, &item.LastOfflineAlertAt); err != nil {
		return Agent{}, err
	}
	item.OfflineAlerts = offlineAlerts == 1
	item.OperatingDays = []int{}
	_ = json.Unmarshal([]byte(operatingDays), &item.OperatingDays)
	return item, nil
}

func normalizeOperatingDays(days []int) []int {
	seen := map[int]bool{}
	out := []int{}
	for _, day := range days {
		if day < 0 || day > 6 || seen[day] {
			continue
		}
		seen[day] = true
		out = append(out, day)
	}
	return out
}

// GetAgentJob verifies that a job is assigned to the agent and returns the job
// with its printer configuration.
func (s *Store) GetAgentJob(ctx context.Context, agentID, jobID string) (PrintJob, Printer, error) {
	var assigned string
	if err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(agent_id,'') FROM print_jobs WHERE id = ?`, jobID).Scan(&assigned); err != nil {
		return PrintJob{}, Printer{}, err
	}
	if assigned != agentID {
		return PrintJob{}, Printer{}, fmt.Errorf("job is not assigned to this agent")
	}
	job, err := s.GetPrintJob(ctx, jobID)
	if err != nil {
		return PrintJob{}, Printer{}, err
	}
	printer, err := s.GetPrinter(ctx, job.PrinterID)
	if err != nil {
		return PrintJob{}, Printer{}, err
	}
	return job, printer, nil
}
