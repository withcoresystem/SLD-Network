package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	connectorpkg "github.com/withcoresystem/sld-network/internal/server/connector"
	"github.com/withcoresystem/sld-network/internal/server/store"
)

type scheduleRequest struct {
	Name            string            `json:"name"`
	TemplateID      string            `json:"templateId"`
	TemplateVersion int               `json:"templateVersion"`
	PrinterID       string            `json:"printerId"`
	ProfileID       string            `json:"profileId"`
	ConnectorID     string            `json:"connectorId"`
	Query           string            `json:"query"`
	Params          map[string]string `json:"params"`
	RowLimit        int               `json:"rowLimit"`
	Copies          int               `json:"copies"`
	ScheduleType    string            `json:"scheduleType"`
	TimeOfDay       string            `json:"timeOfDay"`
	Weekdays        []int             `json:"weekdays"`
	IntervalMinutes int               `json:"intervalMinutes"`
	Timezone        string            `json:"timezone"`
	Enabled         *bool             `json:"enabled"`
}

func (r scheduleRequest) input() store.PrintScheduleInput {
	enabled := true
	if r.Enabled != nil {
		enabled = *r.Enabled
	}
	return store.PrintScheduleInput{
		Name: r.Name, TemplateID: r.TemplateID, TemplateVersion: r.TemplateVersion,
		PrinterID: r.PrinterID, ProfileID: r.ProfileID, ConnectorID: r.ConnectorID, Query: r.Query,
		Params: r.Params, RowLimit: r.RowLimit, Copies: r.Copies, ScheduleType: r.ScheduleType,
		TimeOfDay: r.TimeOfDay, Weekdays: r.Weekdays, IntervalMinutes: r.IntervalMinutes,
		Timezone: r.Timezone, Enabled: enabled,
	}
}

func (s *Server) handleListPrintSchedules(w http.ResponseWriter, r *http.Request) {
	printerIDs, restricted, err := s.allowedPrinterIDs(r.Context(), principal(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "schedule.access_failed", "Could not check printer access")
		return
	}
	out, err := s.store.ListPrintSchedulesScoped(r.Context(), printerIDs, restricted)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "schedule.list_failed", "Could not list schedules")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) handleCreatePrintSchedule(w http.ResponseWriter, r *http.Request) {
	var req scheduleRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if !s.guardSchedulePrinter(w, r, req.ProfileID, req.PrinterID) {
		return
	}
	p := principal(r)
	schedule, err := s.store.CreatePrintSchedule(r.Context(), req.input(), p.User.ID, clientIP(r))
	if err != nil {
		writeScheduleError(w, err, "schedule.create_failed", "Could not create schedule")
		return
	}
	writeJSON(w, http.StatusCreated, schedule)
}

func (s *Server) handleUpdatePrintSchedule(w http.ResponseWriter, r *http.Request) {
	var req scheduleRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	existing, err := s.store.GetPrintSchedule(r.Context(), r.PathValue("id"))
	if err != nil {
		writeScheduleError(w, err, "schedule.read_failed", "Could not read schedule")
		return
	}
	if !s.guardPrinter(w, r, existing.PrinterID) || !s.guardSchedulePrinter(w, r, req.ProfileID, req.PrinterID) {
		return
	}
	p := principal(r)
	schedule, err := s.store.UpdatePrintSchedule(r.Context(), r.PathValue("id"), req.input(), p.User.ID, clientIP(r))
	if err != nil {
		writeScheduleError(w, err, "schedule.update_failed", "Could not update schedule")
		return
	}
	writeJSON(w, http.StatusOK, schedule)
}

func (s *Server) handleDeletePrintSchedule(w http.ResponseWriter, r *http.Request) {
	existing, err := s.store.GetPrintSchedule(r.Context(), r.PathValue("id"))
	if err != nil {
		writeScheduleError(w, err, "schedule.read_failed", "Could not read schedule")
		return
	}
	if !s.guardPrinter(w, r, existing.PrinterID) {
		return
	}
	p := principal(r)
	if err := s.store.DeletePrintSchedule(r.Context(), r.PathValue("id"), p.User.ID, clientIP(r)); err != nil {
		writeScheduleError(w, err, "schedule.delete_failed", "Could not delete schedule")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type scheduleEnabledRequest struct {
	Enabled bool `json:"enabled"`
}

func (s *Server) handleSetPrintScheduleEnabled(w http.ResponseWriter, r *http.Request) {
	var req scheduleEnabledRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	existing, err := s.store.GetPrintSchedule(r.Context(), r.PathValue("id"))
	if err != nil {
		writeScheduleError(w, err, "schedule.read_failed", "Could not read schedule")
		return
	}
	if !s.guardPrinter(w, r, existing.PrinterID) {
		return
	}
	p := principal(r)
	schedule, err := s.store.SetPrintScheduleEnabled(r.Context(), r.PathValue("id"), req.Enabled, p.User.ID, clientIP(r))
	if err != nil {
		writeScheduleError(w, err, "schedule.enable_failed", "Could not change schedule")
		return
	}
	writeJSON(w, http.StatusOK, schedule)
}

func (s *Server) handleRunPrintSchedule(w http.ResponseWriter, r *http.Request) {
	existing, err := s.store.GetPrintSchedule(r.Context(), r.PathValue("id"))
	if err != nil {
		writeScheduleError(w, err, "schedule.read_failed", "Could not read schedule")
		return
	}
	if !s.guardPrinter(w, r, existing.PrinterID) {
		return
	}
	p := principal(r)
	job, _, err := s.firePrintSchedule(r.Context(), existing, nil, true, p.User.ID, clientIP(r))
	if err != nil {
		writeScheduleError(w, err, "schedule.run_failed", "Could not run schedule")
		return
	}
	s.notifyPrintWorker()
	writeJSON(w, http.StatusCreated, job)
}

// firePrintSchedule queues either a static template job or a dataset-backed
// batch when the schedule has a connector.
func (s *Server) firePrintSchedule(ctx context.Context, sch store.PrintSchedule, next *time.Time, runNow bool, actorID, ip string) (store.PrintJob, store.PrintBatch, error) {
	if sch.ProfileID != "" {
		profile, err := s.store.GetPrintProfile(ctx, sch.ProfileID)
		if err != nil {
			return store.PrintJob{}, store.PrintBatch{}, fmt.Errorf("print profile not found")
		}
		if !profile.Enabled {
			return store.PrintJob{}, store.PrintBatch{}, fmt.Errorf("print profile is disabled")
		}
		batch, err := s.runPrintProfileBatch(ctx, profile, nil, profile.Copies, "schedule", actorID, ip)
		if err != nil {
			return store.PrintJob{}, store.PrintBatch{}, err
		}
		if err := s.store.MarkPrintScheduleQueued(ctx, sch.ID, next, actorID, ip, map[string]any{
			"batch": batch.ID, "rows": batch.Total, "printer": profile.PrinterID,
			"profile": profile.ID,
		}); err != nil {
			return store.PrintJob{}, batch, err
		}
		jobs, err := s.store.ListPrintJobs(ctx, store.PrintJobFilter{BatchID: batch.ID, Limit: 1})
		if err != nil || len(jobs) == 0 {
			return store.PrintJob{}, batch, fmt.Errorf("batch created but its job could not be read")
		}
		return jobs[0], batch, nil
	}
	if sch.ConnectorID == "" {
		job, err := s.store.FirePrintSchedule(ctx, sch.ID, next, runNow, actorID, ip)
		return job, store.PrintBatch{}, err
	}
	cfg, savedQuery, err := s.store.ConnectorConfig(ctx, sch.ConnectorID)
	if err != nil {
		return store.PrintJob{}, store.PrintBatch{}, fmt.Errorf("connector not found")
	}
	connector, err := s.store.GetConnector(ctx, sch.ConnectorID)
	if err != nil {
		return store.PrintJob{}, store.PrintBatch{}, fmt.Errorf("connector not found")
	}
	query := strings.TrimSpace(sch.Query)
	if query == "" {
		query = savedQuery
	}
	if query == "" && connectorRequiresQuery(connector.Kind) {
		return store.PrintJob{}, store.PrintBatch{}, fmt.Errorf("schedule has no query")
	}
	limit := sch.RowLimit
	if limit <= 0 || limit > 5000 {
		limit = 100
	}
	preview, err := connectorpkg.RunPreviewParams(ctx, cfg, query, limit, sch.Params)
	if err != nil {
		return store.PrintJob{}, store.PrintBatch{}, err
	}
	if len(preview.Rows) == 0 {
		return store.PrintJob{}, store.PrintBatch{}, fmt.Errorf("query returned no rows")
	}
	rows := applyFieldMap(preview.Rows, connector.FieldMap)
	name := sch.Name + " · " + time.Now().Format("2006-01-02 15:04")
	batch, err := s.store.CreatePrintBatch(ctx, store.CreatePrintBatchInput{
		Name: name, TemplateID: sch.TemplateID, TemplateVersion: sch.TemplateVersion,
		PrinterID: sch.PrinterID, Copies: sch.Copies, DatasetName: connector.Name + ".json",
		Rows: rows, Source: "schedule",
	}, actorID, ip)
	if err != nil {
		return store.PrintJob{}, store.PrintBatch{}, err
	}
	if err := s.store.MarkPrintScheduleQueued(ctx, sch.ID, next, actorID, ip, map[string]any{
		"batch": batch.ID, "rows": batch.Total, "printer": sch.PrinterID,
	}); err != nil {
		return store.PrintJob{}, batch, err
	}
	jobs, err := s.store.ListPrintJobs(ctx, store.PrintJobFilter{BatchID: batch.ID, Limit: 1})
	if err != nil || len(jobs) == 0 {
		return store.PrintJob{}, batch, fmt.Errorf("batch created but its job could not be read")
	}
	return jobs[0], batch, nil
}

func (s *Server) guardSchedulePrinter(w http.ResponseWriter, r *http.Request, profileID, printerID string) bool {
	if strings.TrimSpace(profileID) != "" {
		profile, err := s.store.GetPrintProfile(r.Context(), profileID)
		if err != nil {
			writeError(w, http.StatusNotFound, "profile.not_found", "Print profile not found")
			return false
		}
		printerID = profile.PrinterID
	}
	return s.guardPrinter(w, r, printerID)
}

func writeScheduleError(w http.ResponseWriter, err error, code, message string) {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "schedule.not_found", "Schedule not found")
		return
	}
	writeError(w, http.StatusBadRequest, code, err.Error())
}
