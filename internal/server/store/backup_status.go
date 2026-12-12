package store

import (
	"context"
	"database/sql"
	"strings"
)

// BackupRunStatus is the most recent backup run exposed to local status tools.
type BackupRunStatus struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	FileName   string `json:"fileName,omitempty"`
	Error      string `json:"error,omitempty"`
	CreatedAt  string `json:"createdAt"`
	DurationMS int64  `json:"durationMs"`
	SnapshotID string `json:"snapshotId,omitempty"`
	Bytes      int64  `json:"bytes"`
}

// BackupStatus is a non-secret view of Restic backup configuration and the
// latest run. It is used by `sld-network status --json` and Cockpit.
type BackupStatus struct {
	Configured bool             `json:"configured"`
	Enabled    bool             `json:"enabled"`
	Protocol   string           `json:"protocol,omitempty"`
	Server     string           `json:"server,omitempty"`
	Share      string           `json:"share,omitempty"`
	RepoPath   string           `json:"repoPath,omitempty"`
	MountPoint string           `json:"mountPoint,omitempty"`
	Cron       string           `json:"cron,omitempty"`
	Security   string           `json:"security,omitempty"`
	LastRun    *BackupRunStatus `json:"lastRun,omitempty"`
}

// ReadBackupStatus reads backup settings and the latest run from a database.
// The caller is expected to open the database read-only.
func ReadBackupStatus(ctx context.Context, db *sql.DB) (BackupStatus, error) {
	var status BackupStatus
	values := map[string]string{}
	rows, err := db.QueryContext(ctx, `SELECT key, value FROM system_settings WHERE key LIKE 'backup.%'`)
	if err != nil {
		return status, err
	}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			rows.Close()
			return status, err
		}
		values[key] = value
	}
	if err := rows.Close(); err != nil {
		return status, err
	}
	if err := rows.Err(); err != nil {
		return status, err
	}

	status.Protocol = strings.TrimSpace(values["backup.protocol"])
	status.Server = strings.TrimSpace(values["backup.server"])
	status.Share = strings.TrimSpace(values["backup.share"])
	status.RepoPath = strings.TrimSpace(values["backup.repo_path"])
	status.MountPoint = strings.TrimSpace(values["backup.mount_point"])
	status.Cron = strings.TrimSpace(values["backup.cron"])
	status.Security = strings.TrimSpace(values["backup.security"])
	if status.Protocol == "" && status.RepoPath != "" {
		status.Protocol = "local"
	}
	status.Enabled = values["backup.enabled"] == "true" || values["backup.enabled"] == "1"
	status.Configured = backupConfigured(values)

	var run BackupRunStatus
	err = db.QueryRowContext(ctx, `SELECT id, status, file_name, COALESCE(error, ''),
		created_at, COALESCE(duration_ms, 0), COALESCE(snapshot_id, ''), bytes
		FROM backup_runs ORDER BY created_at DESC LIMIT 1`).
		Scan(&run.ID, &run.Status, &run.FileName, &run.Error, &run.CreatedAt,
			&run.DurationMS, &run.SnapshotID, &run.Bytes)
	if err == nil {
		status.LastRun = &run
	} else if err != sql.ErrNoRows {
		return status, err
	}
	return status, nil
}

func backupConfigured(values map[string]string) bool {
	protocol := strings.ToLower(strings.TrimSpace(values["backup.protocol"]))
	repoPath := strings.TrimSpace(values["backup.repo_path"])
	passwordSet := strings.TrimSpace(values["backup.repo_password"]) != ""
	if repoPath == "" || !passwordSet {
		return false
	}
	switch protocol {
	case "", "local":
		// Local repository under the data directory (or any absolute local path).
		return true
	case "nfs", "smb":
		return strings.TrimSpace(values["backup.server"]) != "" &&
			strings.TrimSpace(values["backup.share"]) != ""
	default:
		return true
	}
}
