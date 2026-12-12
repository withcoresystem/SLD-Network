package api

import (
	"context"
	"time"

	"github.com/withcoresystem/sld-network/internal/server/schedule"
	"github.com/withcoresystem/sld-network/internal/server/store"
)

const schedulerInterval = 30 * time.Second

// StartPrintScheduler runs recurring print schedules. Each loop fires at most
// 50 due schedules; the next run is advanced in the same transaction as the
// queued job so a crash cannot double-fire the same slot.
func (s *Server) StartPrintScheduler(ctx context.Context) {
	go func() {
		s.runDuePrintSchedules(ctx)
		ticker := time.NewTicker(schedulerInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.runDuePrintSchedules(ctx)
			}
		}
	}()
}

func (s *Server) runDuePrintSchedules(ctx context.Context) int {
	if expired, err := s.store.ExpireAgentLeases(ctx); err != nil {
		s.logger.Warn("agent lease expiry failed", "error", err)
	} else if expired > 0 {
		s.logger.Warn("agent jobs marked uncertain", "count", expired)
	}
	now := time.Now().UTC()
	due, err := s.store.DuePrintSchedules(ctx, now)
	if err != nil {
		s.logger.Warn("schedule query failed", "error", err)
		return 0
	}
	fired := 0
	for _, item := range due {
		if ctx.Err() != nil {
			return fired
		}
		next, err := schedule.Next(now, specFromSchedule(item))
		if err != nil {
			s.logger.Warn("schedule next-run calculation failed", "schedule", item.ID, "error", err)
			_ = s.store.AdvancePrintSchedule(ctx, item.ID, timeText(now.Add(time.Hour)), "failed", err.Error(), "", "")
			continue
		}
		if _, _, err := s.firePrintSchedule(ctx, item, &next, false, "", ""); err != nil {
			s.logger.Warn("scheduled print failed", "schedule", item.ID, "error", err)
			_ = s.store.AdvancePrintSchedule(ctx, item.ID, timeText(next), "failed", err.Error(), "", "")
			continue
		}
		fired++
		s.notifyPrintWorker()
	}
	return fired
}

func specFromSchedule(item store.PrintSchedule) schedule.Spec {
	return schedule.Spec{
		Type: item.ScheduleType, TimeOfDay: item.TimeOfDay, Weekdays: item.Weekdays,
		IntervalMinutes: item.IntervalMinutes, Timezone: item.Timezone,
	}
}

func timeText(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
