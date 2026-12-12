package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// PurgePrintHistory deletes terminal print jobs/events and finished batches
// older than before, including their dataset files. Active jobs are untouched.
func (s *Store) PurgePrintHistory(ctx context.Context, before time.Time) (int, error) {
	cutoff := before.UTC().Format(time.RFC3339Nano)
	rows, err := s.db.QueryContext(ctx, `SELECT id, dataset_path FROM print_batches
		WHERE status IN ('done','failed','cancelled') AND created_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	var batchIDs []string
	var datasetPaths []string
	for rows.Next() {
		var id, path string
		if err := rows.Scan(&id, &path); err != nil {
			rows.Close()
			return 0, err
		}
		batchIDs = append(batchIDs, id)
		datasetPaths = append(datasetPaths, path)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}

	jobWhere := "status IN ('sent','failed','cancelled','uncertain') AND (created_at < ?"
	args := []any{cutoff}
	if len(batchIDs) > 0 {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(batchIDs)), ",")
		for _, id := range batchIDs {
			args = append(args, id)
		}
		jobWhere += " OR batch_id IN (" + placeholders + ")"
	}
	jobWhere += ")"

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM print_job_events WHERE job_id IN (
		SELECT id FROM print_jobs WHERE `+jobWhere+`)`, args...); err != nil {
		return 0, err
	}
	resJobs, err := tx.ExecContext(ctx, `DELETE FROM print_jobs WHERE `+jobWhere, args...)
	if err != nil {
		return 0, err
	}
	deleted := 0
	if n, _ := resJobs.RowsAffected(); n > 0 {
		deleted += int(n)
	}
	if len(batchIDs) > 0 {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(batchIDs)), ",")
		batchArgs := make([]any, len(batchIDs))
		for i, id := range batchIDs {
			batchArgs[i] = id
		}
		resBatches, err := tx.ExecContext(ctx, `DELETE FROM print_batches WHERE id IN (`+placeholders+`)`, batchArgs...)
		if err != nil {
			return 0, err
		}
		if n, _ := resBatches.RowsAffected(); n > 0 {
			deleted += int(n)
		}
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: "system", Action: "retention.purged", ResourceType: "print_history",
		ResourceID: "jobs", Metadata: map[string]any{"deleted": deleted, "before": cutoff},
	}); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	for _, path := range datasetPaths {
		if strings.TrimSpace(path) == "" {
			continue
		}
		abs := filepath.Join(s.dataDir, filepath.FromSlash(path))
		if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
			return deleted, fmt.Errorf("remove dataset %s: %w", abs, err)
		}
	}
	return deleted, nil
}
