package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type PrintBatch struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	TemplateID      string `json:"templateId"`
	TemplateName    string `json:"templateName,omitempty"`
	TemplateVersion int    `json:"templateVersion"`
	PrinterID       string `json:"printerId"`
	PrinterName     string `json:"printerName,omitempty"`
	Copies          int    `json:"copies"`
	Status          string `json:"status"`
	Total           int    `json:"total"`
	Completed       int    `json:"completed"`
	Failed          int    `json:"failed"`
	Cancelled       int    `json:"cancelled"`
	DatasetName     string `json:"datasetName"`
	Error           string `json:"error,omitempty"`
	CreatedBy       string `json:"createdBy,omitempty"`
	CreatedAt       string `json:"createdAt"`
	StartedAt       string `json:"startedAt,omitempty"`
	FinishedAt      string `json:"finishedAt,omitempty"`
}

type CreatePrintBatchInput struct {
	Name            string
	TemplateID      string
	TemplateVersion int
	PrinterID       string
	Copies          int
	DatasetName     string
	Rows            []map[string]any
	Source          string
}

const maxBatchRows = 5000

func (s *Store) CreatePrintBatch(ctx context.Context, in CreatePrintBatchInput, actorID, ip string) (PrintBatch, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = strings.TrimSuffix(in.DatasetName, filepath.Ext(in.DatasetName))
		name = strings.TrimSpace(name)
	}
	if name == "" {
		name = "Print batch"
	}
	if in.Copies < 1 || in.Copies > 99 {
		return PrintBatch{}, fmt.Errorf("copies must be between 1 and 99")
	}
	if len(in.Rows) == 0 {
		return PrintBatch{}, fmt.Errorf("dataset has no rows")
	}
	if len(in.Rows) > maxBatchRows {
		return PrintBatch{}, fmt.Errorf("dataset has %d rows; limit is %d", len(in.Rows), maxBatchRows)
	}
	tpl, err := s.GetTemplate(ctx, in.TemplateID, "")
	if err != nil {
		return PrintBatch{}, fmt.Errorf("template not found")
	}
	version := in.TemplateVersion
	if version < 1 {
		version = tpl.LatestVersion
	}
	if version < 1 {
		return PrintBatch{}, fmt.Errorf("template has no published version")
	}
	if _, err := s.GetTemplateVersion(ctx, in.TemplateID, version); err != nil {
		return PrintBatch{}, fmt.Errorf("template version %d not found", version)
	}
	printer, err := s.GetPrinter(ctx, in.PrinterID)
	if err != nil {
		return PrintBatch{}, fmt.Errorf("printer not found")
	}
	if !printer.Enabled {
		return PrintBatch{}, fmt.Errorf("printer is disabled")
	}

	id := NewID("bat")
	relPath := filepath.Join("datasets", id+".json")
	absPath := filepath.Join(s.dataDir, relPath)
	if err := os.MkdirAll(filepath.Dir(absPath), 0o700); err != nil {
		return PrintBatch{}, err
	}
	raw, err := json.Marshal(in.Rows)
	if err != nil {
		return PrintBatch{}, err
	}
	tmp := absPath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return PrintBatch{}, err
	}
	if err := os.Rename(tmp, absPath); err != nil {
		_ = os.Remove(tmp)
		return PrintBatch{}, err
	}

	now := Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		_ = os.Remove(absPath)
		return PrintBatch{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO print_batches(
		id, name, template_id, template_version, printer_id, copies, status,
		total, dataset_path, dataset_name, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, 'queued', ?, ?, ?, NULLIF(?, ''), ?)`,
		id, name, in.TemplateID, version, in.PrinterID, in.Copies, len(in.Rows),
		filepath.ToSlash(relPath), in.DatasetName, actorID, now); err != nil {
		_ = os.Remove(absPath)
		return PrintBatch{}, err
	}
	source := strings.TrimSpace(in.Source)
	if source == "" {
		source = "batch"
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO print_jobs(
		id, template_id, template_version, printer_id, status, copies, requested_by,
		batch_id, row_index, source, created_at)
		VALUES (?, ?, ?, ?, 'queued', ?, NULLIF(?, ''), ?, ?, ?, ?)`)
	if err != nil {
		_ = os.Remove(absPath)
		return PrintBatch{}, err
	}
	for i := range in.Rows {
		jobID := NewID("job")
		if _, err := stmt.ExecContext(ctx, jobID, in.TemplateID, version, in.PrinterID,
			in.Copies, actorID, id, i, source, now); err != nil {
			stmt.Close()
			_ = os.Remove(absPath)
			return PrintBatch{}, err
		}
		if err := insertJobEvent(ctx, tx, jobID, "queued", "Batch row queued", actorID, nil); err != nil {
			stmt.Close()
			_ = os.Remove(absPath)
			return PrintBatch{}, err
		}
	}
	if err := stmt.Close(); err != nil {
		return PrintBatch{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "batch.created",
		ResourceType: "print_batch", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": name, "template": in.TemplateID, "version": version,
			"printer": in.PrinterID, "rows": len(in.Rows), "copies": in.Copies},
	}); err != nil {
		_ = os.Remove(absPath)
		return PrintBatch{}, err
	}
	if err := tx.Commit(); err != nil {
		_ = os.Remove(absPath)
		return PrintBatch{}, err
	}
	return s.GetPrintBatch(ctx, id)
}

func (s *Store) ListPrintBatchesScoped(ctx context.Context, limit int, printerIDs []string, restricted bool) ([]PrintBatch, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	where := ""
	args := []any{}
	if restricted {
		if len(printerIDs) == 0 {
			return []PrintBatch{}, nil
		}
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(printerIDs)), ",")
		where = " WHERE b.printer_id IN (" + placeholders + ")"
		for _, id := range printerIDs {
			args = append(args, id)
		}
	}
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, `SELECT b.id, b.name, b.template_id, COALESCE(t.name,''),
		b.template_version, b.printer_id, COALESCE(p.name,''), b.copies, b.status,
		b.total, b.completed, b.failed, b.cancelled, b.dataset_name, COALESCE(b.error,''),
		COALESCE(b.created_by,''), b.created_at, COALESCE(b.started_at,''), COALESCE(b.finished_at,'')
		FROM print_batches b
		LEFT JOIN templates t ON t.id = b.template_id
		LEFT JOIN printers p ON p.id = b.printer_id`+where+`
		ORDER BY b.created_at DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PrintBatch{}
	for rows.Next() {
		item, err := scanBatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetPrintBatch(ctx context.Context, id string) (PrintBatch, error) {
	row := s.db.QueryRowContext(ctx, `SELECT b.id, b.name, b.template_id, COALESCE(t.name,''),
		b.template_version, b.printer_id, COALESCE(p.name,''), b.copies, b.status,
		b.total, b.completed, b.failed, b.cancelled, b.dataset_name, COALESCE(b.error,''),
		COALESCE(b.created_by,''), b.created_at, COALESCE(b.started_at,''), COALESCE(b.finished_at,'')
		FROM print_batches b
		LEFT JOIN templates t ON t.id = b.template_id
		LEFT JOIN printers p ON p.id = b.printer_id
		WHERE b.id = ?`, id)
	return scanBatch(row)
}

// LoadPrintBatchRows reads the normalized dataset stored for a batch.
func (s *Store) LoadPrintBatchRows(ctx context.Context, id string) ([]map[string]any, error) {
	var relPath string
	if err := s.db.QueryRowContext(ctx,
		`SELECT dataset_path FROM print_batches WHERE id = ?`, id).Scan(&relPath); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(s.dataDir, filepath.FromSlash(relPath)))
	if err != nil {
		return nil, err
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Store) CancelPrintBatch(ctx context.Context, id, actorID, ip string) (PrintBatch, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PrintBatch{}, err
	}
	defer tx.Rollback()
	var status string
	if err := tx.QueryRowContext(ctx,
		`SELECT status FROM print_batches WHERE id = ?`, id).Scan(&status); err != nil {
		return PrintBatch{}, err
	}
	if status == "done" || status == "failed" || status == "cancelled" {
		return PrintBatch{}, fmt.Errorf("batch is %s", status)
	}
	rows, err := tx.QueryContext(ctx,
		`SELECT id FROM print_jobs WHERE batch_id = ? AND status = 'queued'`, id)
	if err != nil {
		return PrintBatch{}, err
	}
	var ids []string
	for rows.Next() {
		var jobID string
		if err := rows.Scan(&jobID); err != nil {
			rows.Close()
			return PrintBatch{}, err
		}
		ids = append(ids, jobID)
	}
	if err := rows.Close(); err != nil {
		return PrintBatch{}, err
	}
	now := Now()
	for _, jobID := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE print_jobs SET status = 'cancelled',
			completed_at = ? WHERE id = ? AND status = 'queued'`, now, jobID); err != nil {
			return PrintBatch{}, err
		}
		if err := insertJobEvent(ctx, tx, jobID, "cancelled", "Batch cancelled", actorID, nil); err != nil {
			return PrintBatch{}, err
		}
	}
	if err := refreshBatchTx(ctx, tx, id); err != nil {
		return PrintBatch{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "batch.cancelled",
		ResourceType: "print_batch", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"cancelled": len(ids)},
	}); err != nil {
		return PrintBatch{}, err
	}
	if err := tx.Commit(); err != nil {
		return PrintBatch{}, err
	}
	return s.GetPrintBatch(ctx, id)
}

func refreshBatchTx(ctx context.Context, tx *sql.Tx, batchID string) error {
	var total, sent, failed, cancelled, pending, uncertain int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*),
		COALESCE(SUM(status = 'sent'), 0),
		COALESCE(SUM(status = 'failed'), 0),
		COALESCE(SUM(status = 'cancelled'), 0),
		COALESCE(SUM(status IN ('queued','sending')), 0),
		COALESCE(SUM(status = 'uncertain'), 0)
		FROM print_jobs WHERE batch_id = ?`, batchID).
		Scan(&total, &sent, &failed, &cancelled, &pending, &uncertain); err != nil {
		return err
	}
	failed += uncertain
	var started string
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(started_at,'') FROM print_batches WHERE id = ?`, batchID).Scan(&started); err != nil {
		return err
	}
	status := "queued"
	finished := any(nil)
	if pending > 0 {
		if started != "" {
			status = "running"
		}
	} else if failed > 0 {
		status = "failed"
		finished = Now()
	} else if sent == 0 && cancelled == total {
		status = "cancelled"
		finished = Now()
	} else {
		status = "done"
		finished = Now()
	}
	errorText := ""
	if failed > 0 {
		_ = tx.QueryRowContext(ctx, `SELECT COALESCE(error,'') FROM print_jobs
			WHERE batch_id = ? AND status IN ('failed','uncertain') ORDER BY completed_at LIMIT 1`, batchID).
			Scan(&errorText)
	}
	_, err := tx.ExecContext(ctx, `UPDATE print_batches SET status = ?, completed = ?,
		failed = ?, cancelled = ?, error = NULLIF(?, ''), finished_at = ? WHERE id = ?`,
		status, sent, failed, cancelled, errorText, finished, batchID)
	return err
}

func scanBatch(row printerScanner) (PrintBatch, error) {
	var item PrintBatch
	if err := row.Scan(&item.ID, &item.Name, &item.TemplateID, &item.TemplateName,
		&item.TemplateVersion, &item.PrinterID, &item.PrinterName, &item.Copies,
		&item.Status, &item.Total, &item.Completed, &item.Failed, &item.Cancelled,
		&item.DatasetName, &item.Error, &item.CreatedBy, &item.CreatedAt,
		&item.StartedAt, &item.FinishedAt); err != nil {
		return PrintBatch{}, err
	}
	return item, nil
}
