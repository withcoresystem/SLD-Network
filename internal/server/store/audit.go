package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"strings"
)

type AuditEvent struct {
	EventID         string
	OccurredAt      string
	ActorType       string
	ActorID         string
	Action          string
	ResourceType    string
	ResourceID      string
	Outcome         string
	Severity        string
	RequestID       string
	TraceID         string
	JobID           string
	AgentID         string
	PrinterID       string
	TemplateID      string
	TemplateVersion int
	ProtocolPackID  string
	SourceIP        string
	BeforeHash      string
	AfterHash       string
	Reason          string
	Metadata        any
}

type auditCanonical struct {
	EventID         string `json:"event_id"`
	OccurredAt      string `json:"occurred_at"`
	ActorType       string `json:"actor_type"`
	ActorID         string `json:"actor_id"`
	Action          string `json:"action"`
	ResourceType    string `json:"resource_type"`
	ResourceID      string `json:"resource_id"`
	Outcome         string `json:"outcome"`
	Severity        string `json:"severity"`
	RequestID       string `json:"request_id"`
	TraceID         string `json:"trace_id"`
	JobID           string `json:"job_id"`
	AgentID         string `json:"agent_id"`
	PrinterID       string `json:"printer_id"`
	TemplateID      string `json:"template_id"`
	TemplateVersion int    `json:"template_version"`
	ProtocolPackID  string `json:"protocol_pack_id"`
	SourceIP        string `json:"source_ip"`
	BeforeHash      string `json:"before_hash"`
	AfterHash       string `json:"after_hash"`
	Reason          string `json:"reason"`
	MetadataJSON    string `json:"metadata"`
}

// WriteAudit appends an audit event. If tx is non-nil, the event is written in
// the same transaction. The caller must treat an error as a failed operation
// for critical actions.
func (s *Store) WriteAudit(ctx context.Context, tx *sql.Tx, ev AuditEvent) error {
	s.auditMu.Lock()
	defer s.auditMu.Unlock()

	own := false
	if tx == nil {
		var err error
		tx, err = s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		own = true
		defer tx.Rollback()
	}

	now := Now()
	if ev.OccurredAt == "" {
		ev.OccurredAt = now
	}
	if ev.EventID == "" {
		ev.EventID = NewID("evt")
	}
	if ev.ActorType == "" {
		ev.ActorType = "system"
	}
	if ev.Outcome == "" {
		ev.Outcome = "success"
	}
	if ev.Severity == "" {
		ev.Severity = "info"
	}
	if ev.ResourceType == "" {
		ev.ResourceType = "system"
	}
	meta := "{}"
	if ev.Metadata != nil {
		b, err := json.Marshal(ev.Metadata)
		if err != nil {
			return err
		}
		meta = string(b)
	}

	segmentKey := now[:10]
	var segmentID int64
	var prevRoot string
	err := tx.QueryRowContext(ctx,
		`SELECT id, prev_root_hash FROM audit_segments WHERE segment_key = ?`, segmentKey).
		Scan(&segmentID, &prevRoot)
	if err == sql.ErrNoRows {
		err = tx.QueryRowContext(ctx,
			`SELECT COALESCE(root_hash,'') FROM audit_segments ORDER BY id DESC LIMIT 1`).Scan(&prevRoot)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO audit_segments(segment_key, started_at, prev_root_hash) VALUES (?, ?, ?)`,
			segmentKey, now, prevRoot)
		if err != nil {
			return err
		}
		segmentID, err = res.LastInsertId()
		if err != nil {
			return err
		}
	} else if err != nil {
		return err
	}

	var lastSeq int64
	prevHash := prevRoot
	err = tx.QueryRowContext(ctx,
		`SELECT event_seq, event_hash FROM audit_events WHERE segment_id = ? ORDER BY event_seq DESC LIMIT 1`,
		segmentID).Scan(&lastSeq, &prevHash)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	seq := lastSeq + 1

	canonical := auditCanonical{
		EventID: ev.EventID, OccurredAt: ev.OccurredAt, ActorType: ev.ActorType,
		ActorID: ev.ActorID, Action: ev.Action, ResourceType: ev.ResourceType,
		ResourceID: ev.ResourceID, Outcome: ev.Outcome, Severity: ev.Severity,
		RequestID: ev.RequestID, TraceID: ev.TraceID, JobID: ev.JobID,
		AgentID: ev.AgentID, PrinterID: ev.PrinterID, TemplateID: ev.TemplateID,
		TemplateVersion: ev.TemplateVersion, ProtocolPackID: ev.ProtocolPackID,
		SourceIP: ev.SourceIP, BeforeHash: ev.BeforeHash, AfterHash: ev.AfterHash,
		Reason: ev.Reason, MetadataJSON: meta,
	}
	raw, err := json.Marshal(canonical)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(append([]byte(prevHash+"\n"), raw...))
	eventHash := hex.EncodeToString(sum[:])

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO audit_events(
			event_id, segment_id, event_seq, occurred_at, recorded_at, actor_type, actor_id,
			action, resource_type, resource_id, outcome, severity, request_id, trace_id,
			job_id, agent_id, printer_id, template_id, template_version, protocol_pack_id,
			source_ip, before_hash, after_hash, reason, metadata_json, prev_hash, event_hash
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ev.EventID, segmentID, seq, ev.OccurredAt, now, ev.ActorType, ev.ActorID,
		ev.Action, ev.ResourceType, ev.ResourceID, ev.Outcome, ev.Severity,
		ev.RequestID, ev.TraceID, ev.JobID, ev.AgentID, ev.PrinterID,
		ev.TemplateID, ev.TemplateVersion, ev.ProtocolPackID, ev.SourceIP,
		ev.BeforeHash, ev.AfterHash, ev.Reason, meta, prevHash, eventHash); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE audit_segments SET last_seq = ?, root_hash = ?, event_count = event_count + 1,
			ended_at = ? WHERE id = ?`, seq, eventHash, now, segmentID); err != nil {
		return err
	}

	if own {
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) AuditCount(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events`).Scan(&n)
	return n, err
}

type AuditRecord struct {
	ID              int64           `json:"-"`
	EventID         string          `json:"eventId"`
	SegmentID       int64           `json:"segmentId"`
	EventSeq        int64           `json:"eventSeq"`
	OccurredAt      string          `json:"occurredAt"`
	RecordedAt      string          `json:"recordedAt"`
	ActorType       string          `json:"actorType"`
	ActorID         string          `json:"actorId,omitempty"`
	ActorName       string          `json:"actorName,omitempty"`
	Action          string          `json:"action"`
	ResourceType    string          `json:"resourceType"`
	ResourceID      string          `json:"resourceId,omitempty"`
	Outcome         string          `json:"outcome"`
	Severity        string          `json:"severity"`
	RequestID       string          `json:"requestId,omitempty"`
	TraceID         string          `json:"traceId,omitempty"`
	JobID           string          `json:"jobId,omitempty"`
	AgentID         string          `json:"agentId,omitempty"`
	PrinterID       string          `json:"printerId,omitempty"`
	TemplateID      string          `json:"templateId,omitempty"`
	TemplateVersion int             `json:"templateVersion,omitempty"`
	SourceIP        string          `json:"sourceIp,omitempty"`
	Reason          string          `json:"reason,omitempty"`
	Metadata        json.RawMessage `json:"metadata,omitempty"`
	PrevHash        string          `json:"prevHash"`
	EventHash       string          `json:"eventHash"`
}

type AuditFilter struct {
	Query    string
	Action   string
	Outcome  string
	Severity string
	ActorID  string
	From     string
	To       string
	Limit    int
	Offset   int
}

func (s *Store) ListAuditEvents(ctx context.Context, f AuditFilter) ([]AuditRecord, int, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	where := []string{"1=1"}
	args := []any{}
	if query := strings.TrimSpace(f.Query); query != "" {
		like := "%" + query + "%"
		where = append(where, `(a.action LIKE ? OR a.resource_id LIKE ? OR a.actor_id LIKE ?
			OR a.request_id LIKE ? OR a.event_id LIKE ? OR a.metadata_json LIKE ?)`)
		args = append(args, like, like, like, like, like, like)
	}
	if action := strings.TrimSpace(f.Action); action != "" {
		where = append(where, `a.action LIKE ?`)
		args = append(args, action+"%")
	}
	if outcome := strings.TrimSpace(f.Outcome); outcome != "" {
		where = append(where, `a.outcome = ?`)
		args = append(args, outcome)
	}
	if severity := strings.TrimSpace(f.Severity); severity != "" {
		where = append(where, `a.severity = ?`)
		args = append(args, severity)
	}
	if actor := strings.TrimSpace(f.ActorID); actor != "" {
		where = append(where, `a.actor_id = ?`)
		args = append(args, actor)
	}
	if from := strings.TrimSpace(f.From); from != "" {
		where = append(where, `a.occurred_at >= ?`)
		args = append(args, from)
	}
	if to := strings.TrimSpace(f.To); to != "" {
		where = append(where, `a.occurred_at <= ?`)
		args = append(args, to)
	}
	clause := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events a WHERE `+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	query := `SELECT a.id, a.event_id, a.segment_id, a.event_seq, a.occurred_at, a.recorded_at,
		a.actor_type, COALESCE(a.actor_id,''), COALESCE(NULLIF(u.display_name,''), u.username, ''),
		a.action, a.resource_type, COALESCE(a.resource_id,''), a.outcome, a.severity,
		COALESCE(a.request_id,''), COALESCE(a.trace_id,''), COALESCE(a.job_id,''),
		COALESCE(a.agent_id,''), COALESCE(a.printer_id,''), COALESCE(a.template_id,''),
		a.template_version, COALESCE(a.source_ip,''), COALESCE(a.reason,''), a.metadata_json,
		a.prev_hash, a.event_hash
		FROM audit_events a LEFT JOIN users u ON u.id = a.actor_id
		WHERE ` + clause + ` ORDER BY a.id DESC LIMIT ? OFFSET ?`
	args = append(args, limit, f.Offset)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []AuditRecord{}
	for rows.Next() {
		var item AuditRecord
		var metadata string
		if err := rows.Scan(&item.ID, &item.EventID, &item.SegmentID, &item.EventSeq,
			&item.OccurredAt, &item.RecordedAt, &item.ActorType, &item.ActorID, &item.ActorName,
			&item.Action, &item.ResourceType, &item.ResourceID, &item.Outcome, &item.Severity,
			&item.RequestID, &item.TraceID, &item.JobID, &item.AgentID, &item.PrinterID,
			&item.TemplateID, &item.TemplateVersion, &item.SourceIP, &item.Reason,
			&metadata, &item.PrevHash, &item.EventHash); err != nil {
			return nil, 0, err
		}
		item.Metadata = json.RawMessage(metadata)
		out = append(out, item)
	}
	return out, total, rows.Err()
}
