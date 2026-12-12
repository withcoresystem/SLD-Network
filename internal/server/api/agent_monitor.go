package api

import (
	"context"
	"fmt"
	"time"

	"github.com/withcoresystem/sld-network/internal/server/store"
)

const agentMonitorInterval = time.Minute

// StartAgentMonitor watches for agents that stop heartbeating during their
// configured operating hours. Alerts are sent once per offline episode; a
// heartbeat clears the marker so a later outage can alert again.
func (s *Server) StartAgentMonitor(ctx context.Context) {
	go func() {
		s.processAgentOfflineAlerts(ctx)
		ticker := time.NewTicker(agentMonitorInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.processAgentOfflineAlerts(ctx)
			}
		}
	}()
}

func (s *Server) processAgentOfflineAlerts(ctx context.Context) int {
	agents, err := s.store.ListAgents(ctx)
	if err != nil {
		s.logger.Warn("agent monitor list failed", "error", err)
		return 0
	}
	now := time.Now()
	alerted := 0
	for _, agent := range agents {
		if agent.Status != "offline" || !agent.OfflineAlerts || agent.LastOfflineAlertAt != "" || agent.LastSeenAt == "" {
			continue
		}
		if !agentOperatingHoursActive(agent, now) {
			continue
		}
		subject := fmt.Sprintf("[SLD] Agent offline · %s", agent.Name)
		body := fmt.Sprintf("Agent: %s\nHost: %s\nPlatform: %s\nLast seen: %s\nDepartment: %s\nTime: %s\n",
			agent.Name, agent.Hostname, agent.Platform, agent.LastSeenAt, agent.FolderName, now.Format(time.RFC3339))
		if queued, _ := s.store.EnqueueNotification(ctx, "agent.offline", subject, body); queued {
			s.notifyNotificationSender()
		}
		// Mark the episode even when notifications are currently disabled so a
		// long outage does not produce a backlog of duplicate alerts.
		if err := s.store.MarkAgentOfflineAlerted(ctx, agent.ID); err != nil {
			s.logger.Warn("agent monitor mark failed", "agent", agent.ID, "error", err)
			continue
		}
		alerted++
	}
	return alerted
}

func agentOperatingHoursActive(agent store.Agent, now time.Time) bool {
	return operatingHoursActive(agent.OperatingStart, agent.OperatingEnd, agent.OperatingDays, now)
}

func operatingHoursActive(start, end string, days []int, now time.Time) bool {
	if len(days) > 0 {
		weekday := int(now.Weekday())
		found := false
		for _, day := range days {
			if day == weekday {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if start == "" || end == "" {
		return true
	}
	startAt, err := time.Parse("15:04", start)
	if err != nil {
		return true
	}
	endAt, err := time.Parse("15:04", end)
	if err != nil {
		return true
	}
	nowMin := now.Hour()*60 + now.Minute()
	startMin := startAt.Hour()*60 + startAt.Minute()
	endMin := endAt.Hour()*60 + endAt.Minute()
	if startMin == endMin {
		return true
	}
	if startMin < endMin {
		return nowMin >= startMin && nowMin < endMin
	}
	return nowMin >= startMin || nowMin < endMin
}
