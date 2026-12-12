package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/withcoresystem/sld-network/internal/print"
	"github.com/withcoresystem/sld-network/internal/server/store"
)

const printWorkerInterval = 800 * time.Millisecond

// StartPrintWorker runs the single in-process queue worker. The app uses one
// writer process, so a single worker keeps ordering and SQLite contention
// predictable.
func (s *Server) StartPrintWorker(ctx context.Context) {
	if recovered, err := s.store.RecoverInterruptedJobs(ctx); err != nil {
		s.logger.Warn("print queue recovery failed", "error", err)
	} else if recovered > 0 {
		s.logger.Warn("print jobs interrupted by restart marked failed", "count", recovered)
	}
	go s.printLoop(ctx)
}

func (s *Server) notifyPrintWorker() {
	select {
	case s.jobWake <- struct{}{}:
	default:
	}
}

func (s *Server) printLoop(ctx context.Context) {
	ticker := time.NewTicker(printWorkerInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.jobWake:
		case <-ticker.C:
		}
		for {
			worked, err := s.processOnePrintJob(ctx)
			if err != nil {
				s.logger.Error("print worker", "error", err)
				break
			}
			if !worked {
				break
			}
		}
	}
}

func (s *Server) notifyPrintFailure(ctx context.Context, job store.PrintJob, printer store.Printer, message string) {
	if printer.Address != "" {
		if !printer.FailureAlerts {
			return
		}
		if !operatingHoursActive(printer.OperatingStart, printer.OperatingEnd, printer.OperatingDays, time.Now()) {
			return
		}
	}
	name := printer.Name
	if name == "" {
		name = printer.ID
	}
	subject := fmt.Sprintf("[SLD] Print failed · %s · %s", name, job.TemplateName)
	body := fmt.Sprintf("Printer: %s\nAddress: %s\nTemplate: %s v%d\nJob: %s\nCopies: %d\nError: %s\nTime: %s\n",
		name, printer.Address, job.TemplateName, job.TemplateVersion, job.ID, job.Copies, message, store.Now())
	if queued, _ := s.store.EnqueueNotification(ctx, "printer.job_failed", subject, body); queued {
		s.notifyNotificationSender()
	}
}

func (s *Server) processOnePrintJob(ctx context.Context) (bool, error) {
	job, ok, err := s.store.ClaimNextPrintJob(ctx)
	if err != nil || !ok {
		return false, err
	}
	printer, err := s.store.GetPrinter(ctx, job.PrinterID)
	if err != nil {
		message := "printer not found: " + err.Error()
		_ = s.store.FinishPrintJob(ctx, job.ID, "failed", 0, "", message, "", "")
		s.notifyPrintFailure(ctx, job, store.Printer{ID: job.PrinterID, Name: job.PrinterName}, message)
		return true, nil
	}
	payload, err := s.buildPrintPayloadForJob(ctx, job, printer)
	if err != nil {
		message := "render failed: " + err.Error()
		_ = s.store.FinishPrintJob(ctx, job.ID, "failed", 0, "", message, "", "")
		s.notifyPrintFailure(ctx, job, printer, message)
		return true, nil
	}
	sum := sha256.Sum256(payload)
	sha := hex.EncodeToString(sum[:])
	if err := print.Send(printer.Address, payload); err != nil {
		if job.Attempts <= printer.RetryLimit {
			delay := time.Duration(printer.RetryDelaySeconds) * time.Second
			next := time.Now().UTC().Add(delay)
			message := fmt.Sprintf("attempt %d failed: %v; retrying in %ds", job.Attempts, err, printer.RetryDelaySeconds)
			if retryErr := s.store.RetryPrintJob(ctx, job.ID, message, next); retryErr != nil {
				s.logger.Error("print retry failed", "job", job.ID, "error", retryErr)
				_ = s.store.FinishPrintJob(ctx, job.ID, "failed", len(payload), sha, "send failed: "+err.Error(), "", "")
			}
			return true, nil
		}
		message := "send failed: " + err.Error()
		_ = s.store.FinishPrintJob(ctx, job.ID, "failed", len(payload), sha, message, "", "")
		s.notifyPrintFailure(ctx, job, printer, message)
		return true, nil
	}
	if err := s.store.FinishPrintJob(ctx, job.ID, "sent", len(payload), sha, "", "", ""); err != nil {
		return true, err
	}
	return true, nil
}
