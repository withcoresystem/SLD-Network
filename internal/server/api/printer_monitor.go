package api

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"
)

const printerMonitorInterval = 2 * time.Minute

// StartPrinterMonitor checks reachable network printers and emits
// offline/recovered events only inside the printer operating window.
func (s *Server) StartPrinterMonitor(ctx context.Context) {
	go func() {
		s.processPrinterStatusChecks(ctx)
		ticker := time.NewTicker(printerMonitorInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.processPrinterStatusChecks(ctx)
			}
		}
	}()
}

func (s *Server) processPrinterStatusChecks(ctx context.Context) int {
	printers, err := s.store.ListPrinters(ctx)
	if err != nil {
		s.logger.Warn("printer monitor list failed", "error", err)
		return 0
	}
	agents, err := s.store.ListAgents(ctx)
	if err != nil {
		s.logger.Warn("printer monitor agent list failed", "error", err)
	}
	agentStatus := make(map[string]string, len(agents))
	agentName := make(map[string]string, len(agents))
	for _, agent := range agents {
		agentStatus[agent.ID] = agent.Status
		agentName[agent.ID] = agent.Name
	}
	now := time.Now()
	checked := 0
	for _, printer := range printers {
		if !printer.Enabled {
			continue
		}
		// Agent-attached printers live on the agent host, so the server cannot
		// reach addresses such as 127.0.0.1. Their health follows the agent.
		if printer.AgentID != "" {
			status := "offline"
			message := "agent is offline"
			if agentStatus[printer.AgentID] == "online" {
				status = "online"
				message = "monitored by agent " + agentName[printer.AgentID]
			}
			if err := s.store.MarkPrinterCheck(ctx, printer.ID, status, message); err != nil {
				s.logger.Warn("printer monitor save failed", "printer", printer.ID, "error", err)
			} else {
				checked++
			}
			continue
		}
		address, ok := printerCheckAddress(printer.Address)
		if !ok {
			continue
		}
		previous := printer.LastCheckStatus
		wasAlerted := printer.LastOfflineAlertAt != ""
		status := "online"
		message := ""
		conn, err := net.DialTimeout("tcp", address, 2*time.Second)
		if err != nil {
			status = "offline"
			message = err.Error()
		} else {
			_ = conn.Close()
		}
		if err := s.store.MarkPrinterCheck(ctx, printer.ID, status, message); err != nil {
			s.logger.Warn("printer monitor save failed", "printer", printer.ID, "error", err)
			continue
		}
		alertAllowed := printer.FailureAlerts && operatingHoursActive(printer.OperatingStart, printer.OperatingEnd, printer.OperatingDays, now)
		switch {
		case status == "offline" && printer.LastOfflineAlertAt == "" && alertAllowed:
			subject := fmt.Sprintf("[SLD] Printer offline · %s", printer.Name)
			body := fmt.Sprintf("Printer: %s\nAddress: %s\nDepartment: %s\nError: %s\nTime: %s\n",
				printer.Name, printer.Address, printer.FolderName, message, now.Format(time.RFC3339))
			if queued, _ := s.store.EnqueueNotification(ctx, "printer.offline", subject, body); queued {
				s.notifyNotificationSender()
			}
			_ = s.store.MarkPrinterOfflineAlerted(ctx, printer.ID)
		case status == "online" && previous == "offline" && alertAllowed && wasAlerted:
			subject := fmt.Sprintf("[SLD] Printer recovered · %s", printer.Name)
			body := fmt.Sprintf("Printer: %s\nAddress: %s\nDepartment: %s\nTime: %s\n",
				printer.Name, printer.Address, printer.FolderName, now.Format(time.RFC3339))
			if queued, _ := s.store.EnqueueNotification(ctx, "printer.recovered", subject, body); queued {
				s.notifyNotificationSender()
			}
		}
		checked++
	}
	return checked
}

func printerCheckAddress(raw string) (string, bool) {
	address := strings.TrimSpace(raw)
	lower := strings.ToLower(address)
	for _, prefix := range []string{"file:", "usb:", "spool:", "lpd:", "smb:", "cups:", "/"} {
		if strings.HasPrefix(lower, prefix) {
			return "", false
		}
	}
	address = strings.TrimPrefix(address, "tcp://")
	address = strings.TrimPrefix(address, "TCP://")
	address = strings.TrimPrefix(address, "socket://")
	if address == "" {
		return "", false
	}
	if !strings.Contains(address, ":") {
		address += ":9100"
	}
	return address, true
}
