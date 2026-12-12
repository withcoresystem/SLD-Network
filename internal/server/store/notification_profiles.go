package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

type NotificationProfile struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Enabled         bool     `json:"enabled"`
	Recipients      string   `json:"recipients"`
	Events          []string `json:"events"`
	SubjectTemplate string   `json:"subjectTemplate"`
	BodyTemplate    string   `json:"bodyTemplate"`
	CreatedAt       string   `json:"createdAt"`
	UpdatedAt       string   `json:"updatedAt"`
}

type NotificationProfileInput struct {
	Name            string   `json:"name"`
	Enabled         bool     `json:"enabled"`
	Recipients      string   `json:"recipients"`
	Events          []string `json:"events"`
	SubjectTemplate string   `json:"subjectTemplate"`
	BodyTemplate    string   `json:"bodyTemplate"`
}

func normalizeNotificationProfile(in NotificationProfileInput) (NotificationProfileInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Recipients = strings.TrimSpace(in.Recipients)
	in.SubjectTemplate = strings.TrimSpace(in.SubjectTemplate)
	in.BodyTemplate = strings.TrimSpace(in.BodyTemplate)
	if in.Name == "" {
		return in, fmt.Errorf("profile name is required")
	}
	seen := map[string]bool{}
	events := make([]string, 0, len(in.Events))
	for _, event := range in.Events {
		event = strings.TrimSpace(event)
		if event == "" || seen[event] {
			continue
		}
		seen[event] = true
		events = append(events, event)
	}
	in.Events = events
	return in, nil
}

func scanNotificationProfile(row printerScanner) (NotificationProfile, error) {
	var item NotificationProfile
	var enabled int
	var eventsJSON string
	if err := row.Scan(&item.ID, &item.Name, &enabled, &item.Recipients, &eventsJSON,
		&item.SubjectTemplate, &item.BodyTemplate, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return NotificationProfile{}, err
	}
	item.Enabled = enabled == 1
	item.Events = []string{}
	_ = json.Unmarshal([]byte(eventsJSON), &item.Events)
	return item, nil
}

func (s *Store) ListNotificationProfiles(ctx context.Context) ([]NotificationProfile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, enabled, recipients, events_json,
		subject_template, body_template, created_at, updated_at
		FROM notification_profiles ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NotificationProfile{}
	for rows.Next() {
		item, err := scanNotificationProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetNotificationProfile(ctx context.Context, id string) (NotificationProfile, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, name, enabled, recipients, events_json,
		subject_template, body_template, created_at, updated_at
		FROM notification_profiles WHERE id = ?`, id)
	return scanNotificationProfile(row)
}

func (s *Store) CreateNotificationProfile(ctx context.Context, in NotificationProfileInput, actorID, ip string) (NotificationProfile, error) {
	in, err := normalizeNotificationProfile(in)
	if err != nil {
		return NotificationProfile{}, err
	}
	eventsJSON, err := json.Marshal(in.Events)
	if err != nil {
		return NotificationProfile{}, err
	}
	id := NewID("ntp")
	now := Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return NotificationProfile{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO notification_profiles(
		id, name, enabled, recipients, events_json, subject_template, body_template,
		created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?)`,
		id, in.Name, boolInt(in.Enabled), in.Recipients, string(eventsJSON),
		in.SubjectTemplate, in.BodyTemplate, actorID, now, now); err != nil {
		return NotificationProfile{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "notification.profile_created",
		ResourceType: "notification_profile", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": in.Name},
	}); err != nil {
		return NotificationProfile{}, err
	}
	if err := tx.Commit(); err != nil {
		return NotificationProfile{}, err
	}
	return s.GetNotificationProfile(ctx, id)
}

func (s *Store) UpdateNotificationProfile(ctx context.Context, id string, in NotificationProfileInput, actorID, ip string) (NotificationProfile, error) {
	in, err := normalizeNotificationProfile(in)
	if err != nil {
		return NotificationProfile{}, err
	}
	eventsJSON, err := json.Marshal(in.Events)
	if err != nil {
		return NotificationProfile{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return NotificationProfile{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE notification_profiles SET name = ?, enabled = ?,
		recipients = ?, events_json = ?, subject_template = ?, body_template = ?, updated_at = ?
		WHERE id = ?`,
		in.Name, boolInt(in.Enabled), in.Recipients, string(eventsJSON),
		in.SubjectTemplate, in.BodyTemplate, Now(), id)
	if err != nil {
		return NotificationProfile{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return NotificationProfile{}, sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "notification.profile_updated",
		ResourceType: "notification_profile", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": in.Name, "enabled": in.Enabled},
	}); err != nil {
		return NotificationProfile{}, err
	}
	if err := tx.Commit(); err != nil {
		return NotificationProfile{}, err
	}
	return s.GetNotificationProfile(ctx, id)
}

func (s *Store) DeleteNotificationProfile(ctx context.Context, id, actorID, ip string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM notification_profiles WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "notification.profile_deleted",
		ResourceType: "notification_profile", ResourceID: id, SourceIP: ip,
	}); err != nil {
		return err
	}
	return tx.Commit()
}
