package store

import (
	"context"
	"fmt"
	"time"
)

// RetryPrintJob puts a failed send attempt back in the queue after a delay.
func (s *Store) RetryPrintJob(ctx context.Context, id, message string, nextAt time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE print_jobs SET status = 'queued',
		next_attempt_at = ?, error = NULLIF(?, ''), started_at = NULL, completed_at = NULL
		WHERE id = ? AND status = 'sending'`, timeText(nextAt), message, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("job is not sending")
	}
	if err := insertJobEvent(ctx, tx, id, "retry", message, "", nil); err != nil {
		return err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: "system", Action: "print.retry",
		ResourceType: "print_job", ResourceID: id,
		Metadata: map[string]any{"error": message, "nextAttemptAt": timeText(nextAt)},
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// ReprintPrintJob queues a new standalone job from a terminal job. Batch rows
// are excluded in v1 because the batch dataset lifecycle is not yet managed.
func (s *Store) ReprintPrintJob(ctx context.Context, id, actorID, ip string) (PrintJob, error) {
	original, err := s.GetPrintJob(ctx, id)
	if err != nil {
		return PrintJob{}, err
	}
	if original.BatchID != "" {
		return PrintJob{}, fmt.Errorf("batch rows cannot be reprinted individually yet")
	}
	switch original.Status {
	case "sent", "failed", "cancelled":
	default:
		return PrintJob{}, fmt.Errorf("job is %s; only finished jobs can be reprinted", original.Status)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PrintJob{}, err
	}
	defer tx.Rollback()
	newID := NewID("job")
	now := Now()
	if _, err := tx.ExecContext(ctx, `INSERT INTO print_jobs(
		id, template_id, template_version, printer_id, status, copies, requested_by,
		source, reprint_of, created_at)
		VALUES (?, ?, ?, ?, 'queued', ?, NULLIF(?, ''), 'reprint', ?, ?)`,
		newID, original.TemplateID, original.TemplateVersion, original.PrinterID,
		original.Copies, actorID, original.ID, now); err != nil {
		return PrintJob{}, err
	}
	if err := insertJobEvent(ctx, tx, newID, "queued", "Reprint of job "+original.ID, actorID, nil); err != nil {
		return PrintJob{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "print.reprint",
		ResourceType: "print_job", ResourceID: newID, SourceIP: ip,
		Metadata: map[string]any{"reprintOf": original.ID},
	}); err != nil {
		return PrintJob{}, err
	}
	if err := tx.Commit(); err != nil {
		return PrintJob{}, err
	}
	return s.GetPrintJob(ctx, newID)
}
