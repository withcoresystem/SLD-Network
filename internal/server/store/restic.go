package store

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const (
	resticTag          = "sld-network"
	resticSnapshotName = "sld-network.db"
)

// ResticSnapshot is the subset of `restic snapshots --json` used by the UI.
type ResticSnapshot struct {
	ID       string   `json:"id"`
	ShortID  string   `json:"shortId"`
	Time     string   `json:"time"`
	Hostname string   `json:"hostname,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Paths    []string `json:"paths,omitempty"`
}

// ResticStatus reports whether the binary and repository are usable.
type ResticStatus struct {
	Available  bool   `json:"available"`
	Path       string `json:"path,omitempty"`
	Version    string `json:"version,omitempty"`
	RepoPath   string `json:"repoPath,omitempty"`
	MountPoint string `json:"mountPoint,omitempty"`
	MountOK    bool   `json:"mountOk"`
	RepoOK     bool   `json:"repoOk"`
	Error      string `json:"error,omitempty"`
}

type resticSummary struct {
	SnapshotID          string `json:"snapshot_id"`
	TotalBytesProcessed int64  `json:"total_bytes_processed"`
	DataAdded           int64  `json:"data_added"`
	TotalFilesProcessed int64  `json:"total_files_processed"`
}

func resticBinary() (string, error) {
	if override := strings.TrimSpace(os.Getenv("SLD_RESTIC_BIN")); override != "" {
		if !filepath.IsAbs(override) {
			return "", fmt.Errorf("SLD_RESTIC_BIN must be an absolute path")
		}
		if info, err := os.Stat(override); err != nil || info.IsDir() {
			return "", fmt.Errorf("SLD_RESTIC_BIN is not executable: %s", override)
		}
		return override, nil
	}
	for _, candidate := range []string{"/usr/libexec/sld-network/restic", "/usr/bin/restic", "/usr/local/bin/restic"} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	if path, err := exec.LookPath("restic"); err == nil {
		return path, nil
	}
	return "", fmt.Errorf("restic binary not found; install restic or set SLD_RESTIC_BIN")
}

func resticVersion(ctx context.Context, binary string) (string, error) {
	cmd := exec.CommandContext(ctx, binary, "version")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("restic version: %w: %s", err, strings.TrimSpace(string(out)))
	}
	re := regexp.MustCompile(`restic\s+([0-9]+\.[0-9]+\.[0-9]+)`)
	if match := re.FindStringSubmatch(string(out)); len(match) == 2 {
		return match[1], nil
	}
	return strings.TrimSpace(string(out)), nil
}

func (s *Store) GetResticStatus(ctx context.Context, settings SystemSettings) ResticStatus {
	return s.resticStatus(ctx, settings)
}

func (s *Store) resticStatus(ctx context.Context, settings SystemSettings) ResticStatus {
	status := ResticStatus{
		RepoPath:   strings.TrimSpace(settings.BackupRepoPath),
		MountPoint: strings.TrimSpace(settings.BackupMountPoint),
	}
	binary, err := resticBinary()
	if err != nil {
		status.Error = err.Error()
		return status
	}
	status.Available = true
	status.Path = binary
	version, err := resticVersion(ctx, binary)
	if err != nil {
		status.Error = err.Error()
		return status
	}
	status.Version = version
	if status.MountPoint != "" {
		status.MountOK = isMountPoint(status.MountPoint)
		if !status.MountOK {
			status.Error = "backup mount point is not mounted"
			return status
		}
	}
	if status.RepoPath == "" {
		status.Error = "Restic repository path is not configured"
		return status
	}
	if _, err := os.Stat(status.RepoPath); err != nil {
		status.Error = err.Error()
		return status
	}
	password, err := s.backupRepoPassword(ctx)
	if err != nil || strings.TrimSpace(password) == "" {
		status.Error = "Restic repository password is not configured"
		return status
	}
	passFile, err := s.writeResticPassword(password)
	if err != nil {
		status.Error = err.Error()
		return status
	}
	defer os.Remove(passFile)
	if _, _, err := s.runRestic(ctx, binary, settings, passFile, "snapshots", "--json"); err != nil {
		status.Error = err.Error()
		return status
	}
	status.RepoOK = true
	return status
}

func (s *Store) writeResticPassword(password string) (string, error) {
	file, err := os.CreateTemp(s.dataDir, ".restic-pass-")
	if err != nil {
		return "", err
	}
	path := file.Name()
	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return "", err
	}
	if _, err := io.WriteString(file, password); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return "", err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

func (s *Store) resticEnv(passFile string) []string {
	tmp := filepath.Join(s.dataDir, ".restic-tmp")
	cache := filepath.Join(s.dataDir, ".restic-cache")
	_ = os.MkdirAll(tmp, 0o700)
	_ = os.MkdirAll(cache, 0o700)
	overrides := map[string]string{
		"HOME":                 s.dataDir,
		"TMPDIR":               tmp,
		"RESTIC_CACHE_DIR":     cache,
		"RESTIC_PASSWORD_FILE": passFile,
	}
	env := make([]string, 0, len(os.Environ())+len(overrides))
	for _, item := range os.Environ() {
		key := strings.SplitN(item, "=", 2)[0]
		if _, ok := overrides[key]; ok {
			continue
		}
		env = append(env, item)
	}
	for key, value := range overrides {
		env = append(env, key+"="+value)
	}
	return env
}

func (s *Store) runRestic(ctx context.Context, binary string, settings SystemSettings, passFile string, args ...string) (string, string, error) {
	fullArgs := append([]string{"-r", strings.TrimSpace(settings.BackupRepoPath)}, args...)
	cmd := exec.CommandContext(ctx, binary, fullArgs...)
	cmd.Env = s.resticEnv(passFile)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		return stdout.String(), stderr.String(), fmt.Errorf("restic %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), stderr.String(), nil
}

func parseResticSummary(output string) resticSummary {
	var summary resticSummary
	scanner := bufio.NewScanner(strings.NewReader(output))
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		var message struct {
			MessageType string `json:"message_type"`
			resticSummary
		}
		if err := json.Unmarshal(scanner.Bytes(), &message); err != nil {
			continue
		}
		if message.MessageType != "summary" {
			continue
		}
		summary = message.resticSummary
	}
	return summary
}

func resticRetentionArgs(settings SystemSettings) []string {
	args := []string{"forget", "--prune"}
	added := false
	if settings.BackupRetentionDaily > 0 {
		args = append(args, "--keep-daily", fmt.Sprintf("%d", settings.BackupRetentionDaily))
		added = true
	}
	if settings.BackupRetentionWeekly > 0 {
		args = append(args, "--keep-weekly", fmt.Sprintf("%d", settings.BackupRetentionWeekly))
		added = true
	}
	if settings.BackupRetentionMonthly > 0 {
		args = append(args, "--keep-monthly", fmt.Sprintf("%d", settings.BackupRetentionMonthly))
		added = true
	}
	if !added {
		return nil
	}
	return args
}

// CreateResticBackup snapshots SQLite with VACUUM INTO, then delegates the
// repository, encryption, deduplication and retention work to Restic.
func (s *Store) CreateResticBackup(ctx context.Context, settings SystemSettings, actorID, ip string) (BackupRun, error) {
	start := time.Now()
	runID := NewID("bak")
	now := Now()
	repo := strings.TrimSpace(settings.BackupRepoPath)
	fail := func(err error) (BackupRun, error) {
		item := BackupRun{
			ID: runID, FileName: "restic-backup-" + now, DestinationType: "restic",
			DestinationPath: repo, Status: "failed", Error: err.Error(), CreatedBy: actorID,
			CreatedAt: now, Engine: "restic", DurationMS: time.Since(start).Milliseconds(),
		}
		_, _ = s.db.ExecContext(ctx, `INSERT INTO backup_runs(
			id, file_name, destination_type, destination_path, bytes, status, error,
			created_by, created_at, engine, duration_ms)
			VALUES (?, ?, 'restic', ?, 0, 'failed', ?, NULLIF(?, ''), ?, 'restic', ?)`,
			runID, item.FileName, repo, err.Error(), actorID, now, item.DurationMS)
		return item, err
	}
	if repo == "" || !filepath.IsAbs(repo) {
		return fail(fmt.Errorf("restic repository path must be absolute"))
	}
	if settings.BackupMountPoint != "" && !isMountPoint(settings.BackupMountPoint) {
		if settings.BackupProtocol == "nfs" || settings.BackupProtocol == "smb" {
			if _, mountErr := s.PrepareResticMount(ctx, settings); mountErr != nil {
				return fail(fmt.Errorf("mount backup repository: %w", mountErr))
			}
		}
		if !isMountPoint(settings.BackupMountPoint) {
			return fail(fmt.Errorf("backup mount point %s is not mounted", settings.BackupMountPoint))
		}
	}
	binary, err := resticBinary()
	if err != nil {
		return fail(err)
	}
	if _, err := resticVersion(ctx, binary); err != nil {
		return fail(err)
	}
	password, err := s.backupRepoPassword(ctx)
	if err != nil {
		return fail(fmt.Errorf("read Restic repository password: %w", err))
	}
	if strings.TrimSpace(password) == "" {
		return fail(fmt.Errorf("restic repository password is not configured"))
	}
	dbInfo, err := os.Stat(s.path)
	if err != nil {
		return fail(fmt.Errorf("stat database: %w", err))
	}
	need := uint64(dbInfo.Size())*5/2 + 128*1024*1024
	if err := checkFreeSpace(s.dataDir, need); err != nil {
		return fail(fmt.Errorf("check free space: %w", err))
	}

	stageDir := filepath.Join(s.dataDir, ".restic-staging")
	_ = os.RemoveAll(stageDir)
	if err := os.MkdirAll(stageDir, 0o700); err != nil {
		return fail(fmt.Errorf("create Restic staging directory: %w", err))
	}
	defer os.RemoveAll(stageDir)
	snapshotPath := filepath.Join(stageDir, resticSnapshotName)
	escaped := strings.ReplaceAll(snapshotPath, "'", "''")
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO '"+escaped+"'"); err != nil {
		return fail(fmt.Errorf("snapshot database: %w", err))
	}

	passFile, err := s.writeResticPassword(password)
	if err != nil {
		return fail(fmt.Errorf("write Restic password file: %w", err))
	}
	defer os.Remove(passFile)
	if err := s.ensureResticRepo(ctx, binary, settings, passFile); err != nil {
		return fail(err)
	}

	args := []string{"backup", snapshotPath}
	for _, name := range []string{"assets", "datasets", "secret.key", "ca", "mssql-tls"} {
		path := filepath.Join(s.dataDir, name)
		if _, err := os.Stat(path); err == nil {
			args = append(args, path)
		}
	}
	args = append(args, "--tag", resticTag, "--host", "sld-network", "--json")
	stdout, _, err := s.runRestic(ctx, binary, settings, passFile, args...)
	if err != nil {
		return fail(err)
	}
	summary := parseResticSummary(stdout)
	fileName := "restic-" + now
	if summary.SnapshotID != "" {
		fileName = "restic-" + summary.SnapshotID
	}
	duration := time.Since(start).Milliseconds()
	warning := ""
	if retentionArgs := resticRetentionArgs(settings); len(retentionArgs) > 0 {
		if _, _, err := s.runRestic(ctx, binary, settings, passFile, retentionArgs...); err != nil {
			warning = "backup completed but retention failed: " + err.Error()
		}
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO backup_runs(
		id, file_name, destination_type, destination_path, bytes, status, error,
		created_by, created_at, engine, snapshot_id, duration_ms)
		VALUES (?, ?, 'restic', ?, ?, 'done', NULLIF(?, ''), NULLIF(?, ''), ?, 'restic', ?, ?)`,
		runID, fileName, repo, summary.TotalBytesProcessed, warning, actorID, now,
		summary.SnapshotID, duration); err != nil {
		return fail(err)
	}
	item := BackupRun{
		ID: runID, FileName: fileName, DestinationType: "restic", DestinationPath: repo,
		Bytes: summary.TotalBytesProcessed, Status: "done", Error: warning,
		CreatedBy: actorID, CreatedAt: now, Engine: "restic",
		SnapshotID: summary.SnapshotID, DurationMS: duration,
	}
	if err := s.WriteAudit(ctx, nil, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "backup.created",
		ResourceType: "backup", ResourceID: runID, SourceIP: ip,
		Metadata: map[string]any{
			"engine": "restic", "repo": repo, "snapshotId": summary.SnapshotID,
			"bytes": summary.TotalBytesProcessed, "durationMs": duration,
		},
	}); err != nil {
		return item, err
	}
	return item, nil
}

type mountRequest struct {
	Protocol          string `json:"protocol"`
	Server            string `json:"server"`
	Share             string `json:"share"`
	Username          string `json:"username,omitempty"`
	Password          string `json:"password,omitempty"`
	Domain            string `json:"domain,omitempty"`
	Security          string `json:"security,omitempty"`
	KerberosPrincipal string `json:"kerberosPrincipal,omitempty"`
	KerberosKeytab    string `json:"kerberosKeytab,omitempty"`
	KerberosPassword  string `json:"kerberosPassword,omitempty"`
	MountPoint        string `json:"mountPoint"`
	RepoPath          string `json:"repoPath"`
}

type mountResult struct {
	OK         bool   `json:"ok"`
	Message    string `json:"message,omitempty"`
	Error      string `json:"error,omitempty"`
	MountPoint string `json:"mountPoint,omitempty"`
	RepoPath   string `json:"repoPath,omitempty"`
}

// PrepareResticMount asks the privileged mount helper to mount an NFS/SMB
// repository. The helper is triggered by a systemd path unit; the app never
// runs mount or edits fstab itself.
func (s *Store) PrepareResticMount(ctx context.Context, settings SystemSettings) (mountResult, error) {
	protocol := strings.ToLower(strings.TrimSpace(settings.BackupProtocol))
	if protocol == "" {
		return mountResult{OK: true}, nil
	}
	if protocol != "nfs" && protocol != "smb" {
		return mountResult{}, fmt.Errorf("backup protocol must be nfs or smb")
	}
	if strings.TrimSpace(settings.BackupServer) == "" || strings.TrimSpace(settings.BackupShare) == "" {
		return mountResult{}, fmt.Errorf("backup server and share are required")
	}
	mountPoint := strings.TrimSpace(settings.BackupMountPoint)
	if mountPoint == "" {
		mountPoint = "/mnt/sld-restic"
	}
	repoPath := strings.TrimSpace(settings.BackupRepoPath)
	if repoPath == "" {
		repoPath = filepath.Join(mountPoint, "repo")
	}
	req := mountRequest{
		Protocol: protocol, Server: strings.TrimSpace(settings.BackupServer),
		Share: strings.TrimSpace(settings.BackupShare), Username: strings.TrimSpace(settings.BackupSMBUsername),
		Security: strings.TrimSpace(settings.BackupSecurity), MountPoint: mountPoint, RepoPath: repoPath,
		KerberosPrincipal: strings.TrimSpace(settings.BackupKerberosPrincipal),
		KerberosKeytab:    strings.TrimSpace(settings.BackupKerberosKeytab),
	}
	if strings.HasPrefix(req.Security, "krb5") && strings.TrimSpace(req.KerberosPrincipal) != "" && req.KerberosKeytab == "" {
		password, err := s.backupKerberosPassword(ctx)
		if err != nil {
			return mountResult{}, err
		}
		req.KerberosPassword = password
	}
	if protocol == "smb" && !strings.HasPrefix(req.Security, "krb5") {
		password, err := s.backupSMBPassword(ctx)
		if err != nil {
			return mountResult{}, err
		}
		if strings.TrimSpace(password) == "" {
			return mountResult{}, fmt.Errorf("smb password is not configured")
		}
		req.Password = password
		req.Domain = "WORKGROUP"
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return mountResult{}, err
	}
	requestPath := filepath.Join(s.dataDir, "backup-mount.request.json")
	resultPath := filepath.Join(s.dataDir, "backup-mount.result.json")
	_ = os.Remove(resultPath)
	tmp := requestPath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return mountResult{}, err
	}
	if err := os.Rename(tmp, requestPath); err != nil {
		_ = os.Remove(tmp)
		return mountResult{}, err
	}
	defer os.Remove(requestPath)
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return mountResult{}, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
		data, err := os.ReadFile(resultPath)
		if err != nil {
			continue
		}
		var res mountResult
		if err := json.Unmarshal(data, &res); err != nil {
			return mountResult{}, fmt.Errorf("parse mount helper result: %w", err)
		}
		_ = os.Remove(resultPath)
		if !res.OK {
			if res.Error == "" {
				res.Error = "mount helper failed"
			}
			return res, fmt.Errorf("%s", res.Error)
		}
		return res, nil
	}
	return mountResult{}, fmt.Errorf("mount helper did not respond; install and enable sld-backup-mount.path")
}

// InitRestic validates access and initializes the repository if it does not
// exist yet. It is used by the Settings wizard.
func (s *Store) InitRestic(ctx context.Context, settings SystemSettings) (ResticStatus, error) {
	repo := strings.TrimSpace(settings.BackupRepoPath)
	if repo == "" || !filepath.IsAbs(repo) {
		return ResticStatus{}, fmt.Errorf("restic repository path must be absolute")
	}
	if settings.BackupMountPoint != "" && !isMountPoint(settings.BackupMountPoint) {
		return ResticStatus{}, fmt.Errorf("backup mount point %s is not mounted", settings.BackupMountPoint)
	}
	binary, err := resticBinary()
	if err != nil {
		return ResticStatus{}, err
	}
	if _, err := resticVersion(ctx, binary); err != nil {
		return ResticStatus{}, err
	}
	password, err := s.backupRepoPassword(ctx)
	if err != nil || strings.TrimSpace(password) == "" {
		return ResticStatus{}, fmt.Errorf("restic repository password is not configured")
	}
	passFile, err := s.writeResticPassword(password)
	if err != nil {
		return ResticStatus{}, err
	}
	defer os.Remove(passFile)
	if err := s.ensureResticRepo(ctx, binary, settings, passFile); err != nil {
		return ResticStatus{}, err
	}
	status := s.resticStatus(ctx, settings)
	if !status.RepoOK {
		return status, fmt.Errorf("%s", status.Error)
	}
	return status, nil
}

func (s *Store) ensureResticRepo(ctx context.Context, binary string, settings SystemSettings, passFile string) error {
	repo := strings.TrimSpace(settings.BackupRepoPath)
	if _, err := os.Stat(filepath.Join(repo, "config")); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		return fmt.Errorf("create Restic repository directory: %w", err)
	}
	if _, _, err := s.runRestic(ctx, binary, settings, passFile, "init"); err != nil {
		return fmt.Errorf("initialize Restic repository: %w", err)
	}
	return nil
}

func (s *Store) ListResticSnapshots(ctx context.Context, settings SystemSettings) ([]ResticSnapshot, error) {
	binary, err := resticBinary()
	if err != nil {
		return nil, err
	}
	if settings.BackupMountPoint != "" && !isMountPoint(settings.BackupMountPoint) {
		return nil, fmt.Errorf("backup mount point %s is not mounted", settings.BackupMountPoint)
	}
	password, err := s.backupRepoPassword(ctx)
	if err != nil || strings.TrimSpace(password) == "" {
		return nil, fmt.Errorf("restic repository password is not configured")
	}
	passFile, err := s.writeResticPassword(password)
	if err != nil {
		return nil, err
	}
	defer os.Remove(passFile)
	stdout, _, err := s.runRestic(ctx, binary, settings, passFile, "snapshots", "--json")
	if err != nil {
		return nil, err
	}
	var raw []struct {
		ID       string   `json:"id"`
		ShortID  string   `json:"short_id"`
		Time     string   `json:"time"`
		Hostname string   `json:"hostname"`
		Tags     []string `json:"tags"`
		Paths    []string `json:"paths"`
	}
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		return nil, fmt.Errorf("parse restic snapshots: %w", err)
	}
	snapshots := make([]ResticSnapshot, 0, len(raw))
	for _, item := range raw {
		snapshots = append(snapshots, ResticSnapshot{
			ID: item.ID, ShortID: item.ShortID, Time: item.Time,
			Hostname: item.Hostname, Tags: item.Tags, Paths: item.Paths,
		})
	}
	return snapshots, nil
}

func (s *Store) CheckRestic(ctx context.Context, settings SystemSettings) (string, error) {
	binary, err := resticBinary()
	if err != nil {
		return "", err
	}
	if settings.BackupMountPoint != "" && !isMountPoint(settings.BackupMountPoint) {
		return "", fmt.Errorf("backup mount point %s is not mounted", settings.BackupMountPoint)
	}
	password, err := s.backupRepoPassword(ctx)
	if err != nil || strings.TrimSpace(password) == "" {
		return "", fmt.Errorf("restic repository password is not configured")
	}
	passFile, err := s.writeResticPassword(password)
	if err != nil {
		return "", err
	}
	defer os.Remove(passFile)
	stdout, stderr, err := s.runRestic(ctx, binary, settings, passFile, "check")
	if err != nil {
		return strings.TrimSpace(stdout + "\n" + stderr), err
	}
	return strings.TrimSpace(stdout + "\n" + stderr), nil
}

var resticSnapshotIDPattern = regexp.MustCompile(`^(latest|[0-9a-f]{8,64})$`)

// StageResticRestore restores a Restic snapshot into a temporary directory,
// verifies SQLite, then stages the existing tar.gz restore path so the current
// restart workflow remains unchanged.
func (s *Store) StageResticRestore(ctx context.Context, settings SystemSettings, snapshotID, actorID, ip string) (string, error) {
	if !resticSnapshotIDPattern.MatchString(snapshotID) {
		return "", fmt.Errorf("invalid Restic snapshot ID")
	}
	binary, err := resticBinary()
	if err != nil {
		return "", err
	}
	if settings.BackupMountPoint != "" && !isMountPoint(settings.BackupMountPoint) {
		return "", fmt.Errorf("backup mount point %s is not mounted", settings.BackupMountPoint)
	}
	password, err := s.backupRepoPassword(ctx)
	if err != nil || strings.TrimSpace(password) == "" {
		return "", fmt.Errorf("restic repository password is not configured")
	}
	dbInfo, err := os.Stat(s.path)
	if err != nil {
		return "", err
	}
	if err := checkFreeSpace(s.dataDir, uint64(dbInfo.Size())*2+256*1024*1024); err != nil {
		return "", err
	}
	passFile, err := s.writeResticPassword(password)
	if err != nil {
		return "", err
	}
	defer os.Remove(passFile)

	restoreDir, err := os.MkdirTemp(s.dataDir, ".restic-restore-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(restoreDir)
	if _, _, err := s.runRestic(ctx, binary, settings, passFile, "restore", snapshotID, "--target", restoreDir, "--json"); err != nil {
		return "", err
	}

	dbPath := filepath.Join(restoreDir, strings.TrimPrefix(filepath.Clean(s.dataDir), string(os.PathSeparator)), ".restic-staging", resticSnapshotName)
	if _, err := os.Stat(dbPath); err != nil {
		if found, findErr := findNamedPath(restoreDir, resticSnapshotName); findErr == nil {
			dbPath = found
		} else {
			return "", fmt.Errorf("restored database not found: %w", err)
		}
	}
	if err := validateSQLiteFile(dbPath); err != nil {
		return "", err
	}
	bundleTmp := filepath.Join(s.dataDir, "restore.pending.tmp")
	if err := writeRestoreBundle(restoreDir, dbPath, bundleTmp); err != nil {
		_ = os.Remove(bundleTmp)
		return "", err
	}
	final := filepath.Join(s.dataDir, "restore.pending.tar.gz")
	if err := os.Rename(bundleTmp, final); err != nil {
		_ = os.Remove(bundleTmp)
		return "", err
	}
	if err := s.WriteAudit(ctx, nil, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "restore.staged",
		ResourceType: "restore", ResourceID: "restic:" + snapshotID, SourceIP: ip,
	}); err != nil {
		return "", err
	}
	return final, nil
}

func writeRestoreBundle(restoredRoot, dbPath, bundlePath string) error {
	out, err := os.OpenFile(bundlePath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	writeErr := func() error {
		if err := addTarFile(tw, dbPath, "sld-network.db"); err != nil {
			return err
		}
		for _, name := range []string{"assets", "datasets", "secret.key", "ca", "mssql-tls"} {
			source, err := findNamedPath(restoredRoot, name)
			if err != nil {
				continue
			}
			info, err := os.Stat(source)
			if err != nil {
				return err
			}
			if !info.IsDir() {
				if err := addTarFile(tw, source, name); err != nil {
					return err
				}
				continue
			}
			if err := filepath.WalkDir(source, func(current string, entry os.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				rel, err := filepath.Rel(source, current)
				if err != nil {
					return err
				}
				tarName := name
				if rel != "." {
					tarName = filepath.ToSlash(filepath.Join(name, rel))
				}
				if entry.IsDir() {
					info, err := entry.Info()
					if err != nil {
						return err
					}
					return tw.WriteHeader(&tar.Header{Name: tarName + "/", Mode: 0o700, Typeflag: tar.TypeDir, ModTime: info.ModTime()})
				}
				return addTarFile(tw, current, tarName)
			}); err != nil {
				return err
			}
		}
		return nil
	}()
	if writeErr == nil {
		writeErr = tw.Close()
	} else {
		_ = tw.Close()
	}
	if err := gz.Close(); err != nil && writeErr == nil {
		writeErr = err
	}
	if err := out.Close(); err != nil && writeErr == nil {
		writeErr = err
	}
	return writeErr
}

func findNamedPath(root, name string) (string, error) {
	var found string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Name() == name && found == "" {
			found = path
			if entry.IsDir() {
				return filepath.SkipDir
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if found == "" {
		return "", os.ErrNotExist
	}
	return found, nil
}

func validateSQLiteFile(path string) error {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil {
		return fmt.Errorf("SQLite integrity check: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("SQLite integrity check failed: %s", result)
	}
	return nil
}

func isMountPoint(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	parent, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return false
	}
	infoStat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return false
	}
	parentStat, ok := parent.Sys().(*syscall.Stat_t)
	if !ok {
		return false
	}
	return infoStat.Dev != parentStat.Dev
}

func checkFreeSpace(path string, need uint64) error {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return err
	}
	free := uint64(stat.Bavail) * uint64(stat.Bsize)
	if free < need {
		return fmt.Errorf("insufficient disk space in %s: %.1f GB free, %.1f GB required",
			path, float64(free)/(1<<30), float64(need)/(1<<30))
	}
	return nil
}
