package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/robfig/cron/v3"
	"github.com/withcoresystem/sld-network/internal/server/secretbox"
)

type SystemSettings struct {
	SidecarPrintEnabled       bool   `json:"sidecarPrintEnabled"`
	SessionTimeoutMinutes     int    `json:"sessionTimeoutMinutes"`
	RetentionEnabled          bool   `json:"retentionEnabled"`
	RetentionDays             int    `json:"retentionDays"`
	RetentionCron             string `json:"retentionCron"`
	BackupEnabled             bool   `json:"backupEnabled"`
	BackupCron                string `json:"backupCron"`
	BackupRepoPath            string `json:"backupRepoPath"`
	BackupMountPoint          string `json:"backupMountPoint"`
	BackupRepoPassword        string `json:"-"`
	BackupRepoPasswordSet     bool   `json:"backupRepoPasswordSet"`
	BackupProtocol            string `json:"backupProtocol"`
	BackupServer              string `json:"backupServer"`
	BackupShare               string `json:"backupShare"`
	BackupSMBUsername         string `json:"backupSmbUsername"`
	BackupSMBPassword         string `json:"-"`
	BackupSMBPasswordSet      bool   `json:"backupSmbPasswordSet"`
	BackupSecurity            string `json:"backupSecurity"`
	BackupKerberosPrincipal   string `json:"backupKerberosPrincipal"`
	BackupKerberosKeytab      string `json:"backupKerberosKeytab"`
	BackupKerberosPassword    string `json:"-"`
	BackupKerberosPasswordSet bool   `json:"backupKerberosPasswordSet"`
	BackupRetentionDaily      int    `json:"backupRetentionDaily"`
	BackupRetentionWeekly     int    `json:"backupRetentionWeekly"`
	BackupRetentionMonthly    int    `json:"backupRetentionMonthly"`
}

const (
	sidecarPrintKey            = "printing.sidecar_enabled"
	sessionTimeoutKey          = "auth.session_timeout_minutes"
	retentionEnabledKey        = "retention.jobs_enabled"
	retentionDaysKey           = "retention.jobs_days"
	retentionCronKey           = "retention.jobs_cron"
	backupEnabledKey           = "backup.enabled"
	backupCronKey              = "backup.cron"
	backupRepoPathKey          = "backup.repo_path"
	backupMountPointKey        = "backup.mount_point"
	backupRepoPasswordKey      = "backup.repo_password"
	backupProtocolKey          = "backup.protocol"
	backupServerKey            = "backup.server"
	backupShareKey             = "backup.share"
	backupSMBUsernameKey       = "backup.smb_username"
	backupSMBPasswordKey       = "backup.smb_password"
	backupSecurityKey          = "backup.security"
	backupKerberosPrincipalKey = "backup.kerberos_principal"
	backupKerberosKeytabKey    = "backup.kerberos_keytab"
	backupKerberosPasswordKey  = "backup.kerberos_password"
	backupRetentionDailyKey    = "backup.retention_daily"
	backupRetentionWeeklyKey   = "backup.retention_weekly"
	backupRetentionMonthlyKey  = "backup.retention_monthly"
	defaultSessionTTL          = 15
	minSessionTTL              = 5
	maxSessionTTL              = 24 * 60
)

func (s *Store) GetSystemSettings(ctx context.Context) (SystemSettings, error) {
	out := SystemSettings{
		SessionTimeoutMinutes:  defaultSessionTTL,
		RetentionDays:          30,
		RetentionCron:          "0 2 * * *",
		BackupCron:             "0 2 * * *",
		BackupRetentionDaily:   7,
		BackupRetentionWeekly:  4,
		BackupRetentionMonthly: 12,
	}
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM system_settings WHERE key IN (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sidecarPrintKey, sessionTimeoutKey, retentionEnabledKey, retentionDaysKey, retentionCronKey,
		backupEnabledKey, backupCronKey, backupRepoPathKey, backupMountPointKey,
		backupRepoPasswordKey, backupRetentionDailyKey, backupRetentionWeeklyKey, backupRetentionMonthlyKey,
		backupProtocolKey, backupServerKey, backupShareKey, backupSMBUsernameKey, backupSMBPasswordKey, backupSecurityKey,
		backupKerberosPrincipalKey, backupKerberosKeytabKey, backupKerberosPasswordKey)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return out, err
		}
		switch key {
		case sidecarPrintKey:
			out.SidecarPrintEnabled = value == "true" || value == "1"
		case sessionTimeoutKey:
			if minutes, err := strconv.Atoi(value); err == nil && minutes > 0 {
				out.SessionTimeoutMinutes = minutes
			}
		case retentionEnabledKey:
			out.RetentionEnabled = value == "true" || value == "1"
		case retentionDaysKey:
			if days, err := strconv.Atoi(value); err == nil && days > 0 {
				out.RetentionDays = days
			}
		case retentionCronKey:
			if value != "" {
				out.RetentionCron = value
			}
		case backupEnabledKey:
			out.BackupEnabled = value == "true" || value == "1"
		case backupCronKey:
			if value != "" {
				out.BackupCron = value
			}
		case backupRepoPathKey:
			out.BackupRepoPath = value
		case backupMountPointKey:
			out.BackupMountPoint = value
		case backupRepoPasswordKey:
			out.BackupRepoPasswordSet = value != ""
		case backupRetentionDailyKey:
			if n, err := strconv.Atoi(value); err == nil && n >= 0 {
				out.BackupRetentionDaily = n
			}
		case backupRetentionWeeklyKey:
			if n, err := strconv.Atoi(value); err == nil && n >= 0 {
				out.BackupRetentionWeekly = n
			}
		case backupRetentionMonthlyKey:
			if n, err := strconv.Atoi(value); err == nil && n >= 0 {
				out.BackupRetentionMonthly = n
			}
		case backupProtocolKey:
			out.BackupProtocol = value
		case backupServerKey:
			out.BackupServer = value
		case backupShareKey:
			out.BackupShare = value
		case backupSMBUsernameKey:
			out.BackupSMBUsername = value
		case backupSMBPasswordKey:
			out.BackupSMBPasswordSet = value != ""
		case backupSecurityKey:
			out.BackupSecurity = value
		case backupKerberosPrincipalKey:
			out.BackupKerberosPrincipal = value
		case backupKerberosKeytabKey:
			out.BackupKerberosKeytab = value
		case backupKerberosPasswordKey:
			out.BackupKerberosPasswordSet = value != ""
		}
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	if err := s.normalizeSystemSettings(&out); err != nil {
		return out, err
	}
	return out, nil
}

func (s *Store) backupRepoPasswordCipher(ctx context.Context) (string, error) {
	var sealed string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM system_settings WHERE key = ?`, backupRepoPasswordKey).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return sealed, nil
}

func (s *Store) backupRepoPassword(ctx context.Context) (string, error) {
	sealed, err := s.backupRepoPasswordCipher(ctx)
	if err != nil || sealed == "" {
		return "", err
	}
	return secretbox.Open(s.secretKey, sealed)
}

func (s *Store) backupSMBPasswordCipher(ctx context.Context) (string, error) {
	var sealed string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM system_settings WHERE key = ?`, backupSMBPasswordKey).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return sealed, nil
}

func (s *Store) backupSMBPassword(ctx context.Context) (string, error) {
	sealed, err := s.backupSMBPasswordCipher(ctx)
	if err != nil || sealed == "" {
		return "", err
	}
	return secretbox.Open(s.secretKey, sealed)
}

func (s *Store) backupKerberosPasswordCipher(ctx context.Context) (string, error) {
	var sealed string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM system_settings WHERE key = ?`, backupKerberosPasswordKey).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return sealed, nil
}

func (s *Store) backupKerberosPassword(ctx context.Context) (string, error) {
	sealed, err := s.backupKerberosPasswordCipher(ctx)
	if err != nil || sealed == "" {
		return "", err
	}
	return secretbox.Open(s.secretKey, sealed)
}

func (s *Store) normalizeSystemSettings(in *SystemSettings) error {
	if in.SessionTimeoutMinutes == 0 {
		in.SessionTimeoutMinutes = defaultSessionTTL
	}
	if in.SessionTimeoutMinutes < minSessionTTL || in.SessionTimeoutMinutes > maxSessionTTL {
		return fmt.Errorf("session timeout must be between %d and %d minutes", minSessionTTL, maxSessionTTL)
	}
	if in.RetentionDays == 0 {
		in.RetentionDays = 30
	}
	if in.RetentionDays < 1 || in.RetentionDays > 3650 {
		return fmt.Errorf("retention days must be between 1 and 3650")
	}
	if in.RetentionCron == "" {
		in.RetentionCron = "0 2 * * *"
	}
	if _, err := cron.ParseStandard(in.RetentionCron); err != nil {
		return fmt.Errorf("retention cron is invalid: %w", err)
	}
	if in.BackupCron == "" {
		in.BackupCron = "0 2 * * *"
	}
	if _, err := cron.ParseStandard(in.BackupCron); err != nil {
		return fmt.Errorf("backup cron is invalid: %w", err)
	}
	in.BackupProtocol = strings.ToLower(strings.TrimSpace(in.BackupProtocol))
	switch in.BackupProtocol {
	case "":
		// Legacy/direct Restic repository path.
	case "nfs", "smb":
		in.BackupServer = strings.TrimSpace(in.BackupServer)
		in.BackupShare = strings.TrimSpace(in.BackupShare)
		in.BackupSMBUsername = strings.TrimSpace(in.BackupSMBUsername)
		if in.BackupServer == "" {
			return fmt.Errorf("backup server is required for %s", in.BackupProtocol)
		}
		if in.BackupShare == "" {
			return fmt.Errorf("backup share is required for %s", in.BackupProtocol)
		}
		if in.BackupMountPoint == "" {
			in.BackupMountPoint = "/mnt/sld-restic"
		}
		if in.BackupRepoPath == "" {
			in.BackupRepoPath = filepath.Join(in.BackupMountPoint, "repo")
		}
		in.BackupSecurity = strings.ToLower(strings.TrimSpace(in.BackupSecurity))
		if in.BackupSecurity == "" {
			if in.BackupProtocol == "smb" {
				in.BackupSecurity = "ntlmssp"
			} else {
				in.BackupSecurity = "sys"
			}
		}
		switch in.BackupProtocol {
		case "nfs":
			// NFS Kerberos is not offered until gssproxy/machine-credential
			// support is validated in the field.
			if in.BackupSecurity == "" {
				in.BackupSecurity = "sys"
			}
			if in.BackupSecurity != "sys" {
				return fmt.Errorf("nfs security must be sys; NFS Kerberos is not supported")
			}
		case "smb":
			switch in.BackupSecurity {
			case "ntlmssp", "krb5", "krb5i", "krb5p":
			default:
				return fmt.Errorf("smb security must be ntlmssp, krb5, krb5i or krb5p")
			}
		}
		if in.BackupProtocol == "smb" && in.BackupSecurity == "ntlmssp" && in.BackupSMBUsername == "" {
			return fmt.Errorf("smb username is required for password authentication")
		}
		in.BackupKerberosPrincipal = strings.TrimSpace(in.BackupKerberosPrincipal)
		in.BackupKerberosKeytab = strings.TrimSpace(in.BackupKerberosKeytab)
		if in.BackupKerberosKeytab != "" && !filepath.IsAbs(in.BackupKerberosKeytab) {
			return fmt.Errorf("kerberos keytab must be an absolute path")
		}
	default:
		return fmt.Errorf("backup protocol must be nfs or smb")
	}
	in.BackupRepoPath = strings.TrimSpace(in.BackupRepoPath)
	in.BackupMountPoint = strings.TrimSpace(in.BackupMountPoint)
	if in.BackupRetentionDaily < 0 || in.BackupRetentionWeekly < 0 || in.BackupRetentionMonthly < 0 {
		return fmt.Errorf("backup retention values must be zero or positive")
	}
	if in.BackupRetentionDaily > 3650 || in.BackupRetentionWeekly > 3650 || in.BackupRetentionMonthly > 3650 {
		return fmt.Errorf("backup retention values are too large")
	}
	if in.BackupEnabled && in.BackupRepoPath == "" {
		return fmt.Errorf("restic repository path is required when backup is enabled")
	}
	if in.BackupRepoPath != "" && !filepath.IsAbs(in.BackupRepoPath) {
		return fmt.Errorf("restic repository path must be absolute")
	}
	if in.BackupMountPoint != "" && !filepath.IsAbs(in.BackupMountPoint) {
		return fmt.Errorf("backup mount point must be an absolute path")
	}
	return nil
}

func (s *Store) UpdateSystemSettings(ctx context.Context, in SystemSettings, actorID, ip string) (SystemSettings, error) {
	if err := s.normalizeSystemSettings(&in); err != nil {
		return SystemSettings{}, err
	}
	repoPasswordCipher, err := s.backupRepoPasswordCipher(ctx)
	if err != nil {
		return SystemSettings{}, err
	}
	if in.BackupRepoPassword != "" {
		repoPasswordCipher, err = secretbox.Seal(s.secretKey, in.BackupRepoPassword)
		if err != nil {
			return SystemSettings{}, fmt.Errorf("encrypt Restic repository password: %w", err)
		}
	}
	if in.BackupEnabled && repoPasswordCipher == "" && in.BackupRepoPassword == "" {
		return SystemSettings{}, fmt.Errorf("restic repository password is required when backup is enabled")
	}
	smbPasswordCipher, err := s.backupSMBPasswordCipher(ctx)
	if err != nil {
		return SystemSettings{}, err
	}
	if in.BackupSMBPassword != "" {
		smbPasswordCipher, err = secretbox.Seal(s.secretKey, in.BackupSMBPassword)
		if err != nil {
			return SystemSettings{}, fmt.Errorf("encrypt SMB password: %w", err)
		}
	}
	if in.BackupProtocol == "smb" && in.BackupSecurity == "ntlmssp" && in.BackupEnabled && smbPasswordCipher == "" && in.BackupSMBPassword == "" {
		return SystemSettings{}, fmt.Errorf("smb password is required when backup is enabled")
	}
	kerberosPasswordCipher, err := s.backupKerberosPasswordCipher(ctx)
	if err != nil {
		return SystemSettings{}, err
	}
	if in.BackupKerberosPassword != "" {
		kerberosPasswordCipher, err = secretbox.Seal(s.secretKey, in.BackupKerberosPassword)
		if err != nil {
			return SystemSettings{}, fmt.Errorf("encrypt Kerberos password: %w", err)
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SystemSettings{}, err
	}
	defer tx.Rollback()
	values := map[string]string{
		sidecarPrintKey:            boolString(in.SidecarPrintEnabled),
		sessionTimeoutKey:          strconv.Itoa(in.SessionTimeoutMinutes),
		retentionEnabledKey:        boolString(in.RetentionEnabled),
		retentionDaysKey:           strconv.Itoa(in.RetentionDays),
		retentionCronKey:           in.RetentionCron,
		backupEnabledKey:           boolString(in.BackupEnabled),
		backupCronKey:              in.BackupCron,
		backupRepoPathKey:          in.BackupRepoPath,
		backupMountPointKey:        in.BackupMountPoint,
		backupRepoPasswordKey:      repoPasswordCipher,
		backupProtocolKey:          in.BackupProtocol,
		backupServerKey:            in.BackupServer,
		backupShareKey:             in.BackupShare,
		backupSMBUsernameKey:       in.BackupSMBUsername,
		backupSMBPasswordKey:       smbPasswordCipher,
		backupSecurityKey:          in.BackupSecurity,
		backupKerberosPrincipalKey: in.BackupKerberosPrincipal,
		backupKerberosKeytabKey:    in.BackupKerberosKeytab,
		backupKerberosPasswordKey:  kerberosPasswordCipher,
		backupRetentionDailyKey:    strconv.Itoa(in.BackupRetentionDaily),
		backupRetentionWeeklyKey:   strconv.Itoa(in.BackupRetentionWeekly),
		backupRetentionMonthlyKey:  strconv.Itoa(in.BackupRetentionMonthly),
	}
	for key, value := range values {
		if _, err := tx.ExecContext(ctx, `INSERT INTO system_settings(key, value, updated_at, updated_by)
			VALUES (?, ?, ?, NULLIF(?, ''))
			ON CONFLICT(key) DO UPDATE SET value = excluded.value,
			updated_at = excluded.updated_at, updated_by = excluded.updated_by`,
			key, value, Now(), actorID); err != nil {
			return SystemSettings{}, fmt.Errorf("save settings: %w", err)
		}
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "settings.updated",
		ResourceType: "system_settings", ResourceID: "system", SourceIP: ip,
		Metadata: map[string]any{
			"sidecarPrintEnabled":   in.SidecarPrintEnabled,
			"sessionTimeoutMinutes": in.SessionTimeoutMinutes,
			"backupRepoPath":        in.BackupRepoPath,
			"backupRetentionDaily":  in.BackupRetentionDaily,
		},
	}); err != nil {
		return SystemSettings{}, err
	}
	if err := tx.Commit(); err != nil {
		return SystemSettings{}, err
	}
	in.BackupRepoPassword = ""
	in.BackupRepoPasswordSet = repoPasswordCipher != ""
	in.BackupSMBPassword = ""
	in.BackupSMBPasswordSet = smbPasswordCipher != ""
	in.BackupKerberosPassword = ""
	in.BackupKerberosPasswordSet = kerberosPasswordCipher != ""
	return in, nil
}

func boolString(value bool) string {
	if value {
		return "true"
	}
	return "false"
}
