package store

import (
	"context"
	"testing"
)

func TestReadBackupStatusNotConfigured(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	status, err := ReadBackupStatus(ctx, st.DB())
	if err != nil {
		t.Fatal(err)
	}
	if status.Configured || status.Enabled || status.LastRun != nil {
		t.Fatalf("default backup status = %+v", status)
	}
}

func TestReadBackupStatusConfiguredAndLastRun(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	settings, err := st.GetSystemSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.BackupEnabled = true
	settings.BackupProtocol = "nfs"
	settings.BackupServer = "192.168.1.10"
	settings.BackupShare = "/srv/sld-restic"
	settings.BackupMountPoint = "/mnt/sld-restic"
	settings.BackupRepoPath = "/mnt/sld-restic/repo"
	settings.BackupRepoPassword = "repo-secret"
	settings.BackupCron = "0 2 * * *"
	if _, err := st.UpdateSystemSettings(ctx, settings, user.ID, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().ExecContext(ctx, `INSERT INTO backup_runs(
		id, file_name, destination_type, destination_path, bytes, status, error,
		created_by, created_at, engine, snapshot_id, duration_ms)
		VALUES ('bak_test', 'restic-snap', 'restic', '/mnt/sld-restic/repo',
		1234, 'done', NULL, ?, '2026-12-11T09:00:00Z', 'restic', 'snap-1', 4200)`,
		user.ID); err != nil {
		t.Fatal(err)
	}

	status, err := ReadBackupStatus(ctx, st.DB())
	if err != nil {
		t.Fatal(err)
	}
	if !status.Configured || !status.Enabled {
		t.Fatalf("status = %+v", status)
	}
	if status.Protocol != "nfs" || status.RepoPath != "/mnt/sld-restic/repo" {
		t.Fatalf("settings = %+v", status)
	}
	if status.LastRun == nil || status.LastRun.Status != "done" ||
		status.LastRun.SnapshotID != "snap-1" || status.LastRun.DurationMS != 4200 {
		t.Fatalf("last run = %+v", status.LastRun)
	}
}

func TestReadBackupStatusLocalRepository(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	settings, err := st.GetSystemSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.BackupEnabled = true
	settings.BackupProtocol = ""
	settings.BackupRepoPath = "/var/lib/sld-network/restic-repo"
	settings.BackupRepoPassword = "repo-secret"
	if _, err := st.UpdateSystemSettings(ctx, settings, user.ID, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	status, err := ReadBackupStatus(ctx, st.DB())
	if err != nil {
		t.Fatal(err)
	}
	if !status.Configured || status.Protocol != "local" {
		t.Fatalf("local status = %+v", status)
	}
}

func TestReadBackupStatusDisabledStillConfigured(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	settings, err := st.GetSystemSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.BackupEnabled = false
	settings.BackupProtocol = "smb"
	settings.BackupServer = "ad.coresystem.int"
	settings.BackupShare = "srv-data"
	settings.BackupSMBUsername = "backupuser"
	settings.BackupMountPoint = "/mnt/sld-restic"
	settings.BackupRepoPath = "/mnt/sld-restic/repo"
	settings.BackupRepoPassword = "repo-secret"
	if _, err := st.UpdateSystemSettings(ctx, settings, user.ID, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	status, err := ReadBackupStatus(ctx, st.DB())
	if err != nil {
		t.Fatal(err)
	}
	if !status.Configured || status.Enabled {
		t.Fatalf("status = %+v", status)
	}
}
