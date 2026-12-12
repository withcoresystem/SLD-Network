package api

import (
	"context"
	"time"

	"github.com/robfig/cron/v3"
)

const maintenanceInterval = 30 * time.Second

// StartMaintenanceScheduler runs server-side retention according to the cron
// expression in Settings. It keeps the next-run time in memory and re-reads
// settings on every tick so changes apply without restart.
func (s *Server) StartMaintenanceScheduler(ctx context.Context) {
	go func() {
		var nextRetention time.Time
		var lastRetentionCron string
		var nextBackup time.Time
		var lastBackupCron string
		ticker := time.NewTicker(maintenanceInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := s.store.PurgeExpiredSessions(ctx); err != nil {
					s.logger.Warn("session purge failed", "error", err)
				}
				settings, err := s.store.GetSystemSettings(ctx)
				if err != nil {
					s.logger.Warn("maintenance settings failed", "error", err)
					continue
				}
				now := time.Now()

				if !settings.RetentionEnabled {
					nextRetention = time.Time{}
				} else {
					if lastRetentionCron != settings.RetentionCron {
						lastRetentionCron = settings.RetentionCron
						nextRetention = time.Time{}
					}
					schedule, err := cron.ParseStandard(settings.RetentionCron)
					if err != nil {
						s.logger.Warn("retention cron invalid", "cron", settings.RetentionCron, "error", err)
					} else if nextRetention.IsZero() {
						nextRetention = schedule.Next(now)
					} else if !now.Before(nextRetention) {
						before := now.AddDate(0, 0, -settings.RetentionDays)
						deleted, err := s.store.PurgePrintHistory(ctx, before)
						if err != nil {
							s.logger.Warn("retention purge failed", "error", err)
						} else {
							s.logger.Info("retention purge", "deleted", deleted, "before", before.Format(time.RFC3339))
						}
						nextRetention = schedule.Next(now)
					}
				}

				if !settings.BackupEnabled {
					nextBackup = time.Time{}
				} else {
					if lastBackupCron != settings.BackupCron {
						lastBackupCron = settings.BackupCron
						nextBackup = time.Time{}
					}
					backupSchedule, err := cron.ParseStandard(settings.BackupCron)
					if err != nil {
						s.logger.Warn("backup cron invalid", "cron", settings.BackupCron, "error", err)
					} else if nextBackup.IsZero() {
						nextBackup = backupSchedule.Next(now)
					} else if !now.Before(nextBackup) {
						item, err := s.store.CreateBackup(ctx, settings, "", "")
						if err != nil {
							s.logger.Warn("scheduled backup failed", "error", err)
						} else {
							s.logger.Info("scheduled backup", "file", item.DestinationPath, "bytes", item.Bytes)
						}
						nextBackup = backupSchedule.Next(now)
					}
				}
			}
		}
	}()
}
