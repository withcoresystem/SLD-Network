package store

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type BackupRun struct {
	ID              string `json:"id"`
	FileName        string `json:"fileName"`
	DestinationType string `json:"destinationType"`
	DestinationPath string `json:"destinationPath"`
	Bytes           int64  `json:"bytes"`
	Status          string `json:"status"`
	Error           string `json:"error,omitempty"`
	CreatedBy       string `json:"createdBy,omitempty"`
	CreatedAt       string `json:"createdAt"`
	Engine          string `json:"engine,omitempty"`
	SnapshotID      string `json:"snapshotId,omitempty"`
	DurationMS      int64  `json:"durationMs,omitempty"`
}

// CreateBackup delegates the backup work to Restic. The built-in bundle
// creation path has been removed; the function name is kept for existing
// scheduler/API call sites.
func (s *Store) CreateBackup(ctx context.Context, settings SystemSettings, actorID, ip string) (BackupRun, error) {
	return s.CreateResticBackup(ctx, settings, actorID, ip)
}

func (s *Store) ListBackups(ctx context.Context, limit int) ([]BackupRun, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, file_name, destination_type, destination_path,
		bytes, status, COALESCE(error,''), COALESCE(created_by,''), created_at,
		COALESCE(engine,'restic'), COALESCE(snapshot_id,''), COALESCE(duration_ms,0)
		FROM backup_runs ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BackupRun{}
	for rows.Next() {
		var item BackupRun
		if err := rows.Scan(&item.ID, &item.FileName, &item.DestinationType, &item.DestinationPath,
			&item.Bytes, &item.Status, &item.Error, &item.CreatedBy, &item.CreatedAt,
			&item.Engine, &item.SnapshotID, &item.DurationMS); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

type PendingRestoreInfo struct {
	Pending  bool   `json:"pending"`
	Size     int64  `json:"size"`
	StagedAt string `json:"stagedAt,omitempty"`
}

// PendingRestore reports whether a bundle is staged for the next restart.
func PendingRestore(dataDir string) (PendingRestoreInfo, error) {
	info, err := os.Stat(filepath.Join(dataDir, "restore.pending.tar.gz"))
	if os.IsNotExist(err) {
		return PendingRestoreInfo{}, nil
	}
	if err != nil {
		return PendingRestoreInfo{}, err
	}
	return PendingRestoreInfo{
		Pending:  true,
		Size:     info.Size(),
		StagedAt: info.ModTime().UTC().Format(time.RFC3339),
	}, nil
}

// DiscardPendingRestore removes a staged bundle without applying it.
func DiscardPendingRestore(dataDir string) error {
	err := os.Remove(filepath.Join(dataDir, "restore.pending.tar.gz"))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// ApplyPendingRestore swaps the data directory with a staged restore before
// the store opens. It is called only during startup.
func ApplyPendingRestore(dataDir string) error {
	pending := filepath.Join(dataDir, "restore.pending.tar.gz")
	if _, err := os.Stat(pending); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	previous, err := applyRestoreArchive(dataDir, pending)
	if err != nil {
		return err
	}
	// The staged bundle travelled into the pre-restore directory with the old
	// data dir; remove it so a second restart does not re-apply it.
	_ = os.Remove(filepath.Join(previous, "restore.pending.tar.gz"))
	return nil
}

func applyRestoreArchive(dataDir, archive string) (string, error) {
	staging, err := os.MkdirTemp(filepath.Dir(dataDir), ".sld-restore-")
	if err != nil {
		return "", err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(staging)
		}
	}()
	if err := extractBackupArchive(archive, staging); err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(staging, "sld-network.db")); err != nil {
		return "", fmt.Errorf("staged restore has no database: %w", err)
	}
	previous := dataDir + ".pre-restore-" + time.Now().UTC().Format("20060102-150405")
	if err := os.Rename(dataDir, previous); err != nil {
		return "", fmt.Errorf("move current data: %w", err)
	}
	if err := os.Rename(staging, dataDir); err != nil {
		_ = os.Rename(previous, dataDir)
		return "", fmt.Errorf("activate restore: %w", err)
	}
	cleanup = false
	return previous, nil
}

func extractBackupArchive(path, destination string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.Clean(filepath.ToSlash(header.Name))
		if name == "." || strings.HasPrefix(name, "../") || strings.Contains(name, "/../") {
			return fmt.Errorf("archive contains unsafe path")
		}
		target := filepath.Join(destination, filepath.FromSlash(name))
		if !strings.HasPrefix(target, filepath.Clean(destination)+string(os.PathSeparator)) {
			return fmt.Errorf("archive path escapes destination")
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				_ = out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		}
	}
}

func addTarFile(tw *tar.Writer, path, name string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: int64(info.Mode().Perm()), Size: info.Size(), ModTime: info.ModTime(), Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	_, err = io.Copy(tw, file)
	return err
}
