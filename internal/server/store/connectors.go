package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/withcoresystem/sld-network/internal/server/connector"
	"github.com/withcoresystem/sld-network/internal/server/secretbox"
)

type Connector struct {
	ID                string            `json:"id"`
	Name              string            `json:"name"`
	Kind              string            `json:"kind"`
	Host              string            `json:"host,omitempty"`
	Port              int               `json:"port,omitempty"`
	Database          string            `json:"database,omitempty"`
	Username          string            `json:"username,omitempty"`
	HasSecret         bool              `json:"hasSecret"`
	Path              string            `json:"path,omitempty"`
	SSLMode           string            `json:"sslMode,omitempty"`
	Query             string            `json:"query,omitempty"`
	QueryLimit        int               `json:"queryLimit"`
	TimeoutSeconds    int               `json:"timeoutSeconds"`
	Status            string            `json:"status"`
	LastTestAt        string            `json:"lastTestAt,omitempty"`
	LastTestStatus    string            `json:"lastTestStatus,omitempty"`
	LastTestError     string            `json:"lastTestError,omitempty"`
	SchemaFingerprint string            `json:"schemaFingerprint,omitempty"`
	SchemaDrift       bool              `json:"schemaDrift"`
	Options           map[string]any    `json:"options"`
	FieldMap          map[string]string `json:"fieldMap"`
	LastHealthAt      string            `json:"lastHealthAt,omitempty"`
	HealthStatus      string            `json:"healthStatus"`
	HealthError       string            `json:"healthError,omitempty"`
	HealthFailCount   int               `json:"healthFailCount"`
	DriftDetectedAt   string            `json:"driftDetectedAt,omitempty"`
	CreatedBy         string            `json:"createdBy,omitempty"`
	CreatedAt         string            `json:"createdAt"`
	UpdatedAt         string            `json:"updatedAt"`
}

type ConnectorInput struct {
	Name           string            `json:"name"`
	Kind           string            `json:"kind"`
	Host           string            `json:"host"`
	Port           int               `json:"port"`
	Database       string            `json:"database"`
	Username       string            `json:"username"`
	Password       string            `json:"password"`
	ClearSecret    bool              `json:"clearSecret"`
	Path           string            `json:"path"`
	SSLMode        string            `json:"sslMode"`
	Query          string            `json:"query"`
	QueryLimit     int               `json:"queryLimit"`
	TimeoutSeconds int               `json:"timeoutSeconds"`
	Status         string            `json:"status"`
	Options        map[string]any    `json:"options"`
	FieldMap       map[string]string `json:"fieldMap"`
}

func normalizeConnectorInput(in ConnectorInput) (ConnectorInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	in.Host = strings.TrimSpace(in.Host)
	in.Database = strings.TrimSpace(in.Database)
	in.Username = strings.TrimSpace(in.Username)
	in.Path = strings.TrimSpace(in.Path)
	in.SSLMode = strings.ToLower(strings.TrimSpace(in.SSLMode))
	in.Status = strings.ToLower(strings.TrimSpace(in.Status))
	in.Query = strings.TrimSpace(in.Query)
	if in.Name == "" {
		return in, fmt.Errorf("connector name is required")
	}
	switch in.Kind {
	case "postgres", "postgresql":
		in.Kind = "postgres"
	case "mysql", "mariadb":
		in.Kind = "mysql"
	case "sqlserver", "mssql":
		in.Kind = "sqlserver"
	case "sqlite", "sqlite3":
		in.Kind = "sqlite"
	case "csv", "json", "xlsx", "excel", "xls":
		if in.Kind == "excel" || in.Kind == "xls" {
			in.Kind = "xlsx"
		}
	case "access", "accdb", "mdb":
		in.Kind = "access"
	case "http", "rest", "restapi":
		in.Kind = "http"
	case "sidecar", "pack":
		in.Kind = "sidecar"
	default:
		return in, fmt.Errorf("unsupported connector kind")
	}
	switch in.Kind {
	case "sqlite", "csv", "json", "xlsx", "access":
		if in.Path == "" {
			return in, fmt.Errorf("file path is required")
		}
	case "http", "sidecar":
		if in.Host == "" && in.Path == "" {
			return in, fmt.Errorf("base URL is required")
		}
	default:
		if in.Host == "" {
			return in, fmt.Errorf("host is required")
		}
	}
	if in.Port < 0 || in.Port > 65535 {
		return in, fmt.Errorf("port must be between 0 and 65535")
	}
	if in.QueryLimit <= 0 {
		in.QueryLimit = 100
	}
	if in.QueryLimit > 5000 {
		in.QueryLimit = 5000
	}
	if in.TimeoutSeconds <= 0 {
		in.TimeoutSeconds = 15
	}
	if in.TimeoutSeconds > 60 {
		in.TimeoutSeconds = 60
	}
	if in.Status == "" {
		in.Status = "draft"
	}
	if in.Status != "draft" && in.Status != "active" && in.Status != "disabled" {
		return in, fmt.Errorf("status must be draft, active or disabled")
	}
	if in.Query != "" && isSQLKind(in.Kind) {
		if err := connector.ValidateQuery(in.Query); err != nil {
			return in, err
		}
	}
	if in.Options == nil {
		in.Options = map[string]any{}
	}
	cleanMap := map[string]string{}
	for token, column := range in.FieldMap {
		token = strings.TrimSpace(token)
		column = strings.TrimSpace(column)
		if token != "" && column != "" {
			cleanMap[token] = column
		}
	}
	in.FieldMap = cleanMap
	return in, nil
}

func isSQLKind(kind string) bool {
	switch kind {
	case "postgres", "mysql", "sqlserver", "sqlite":
		return true
	}
	return false
}

func (s *Store) CreateConnector(ctx context.Context, in ConnectorInput, actorID, ip string) (Connector, error) {
	in, err := normalizeConnectorInput(in)
	if err != nil {
		return Connector{}, err
	}
	cipher := ""
	if in.Password != "" {
		cipher, err = secretbox.Seal(s.secretKey, in.Password)
		if err != nil {
			return Connector{}, err
		}
	}
	id := NewID("con")
	now := Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Connector{}, err
	}
	defer tx.Rollback()
	fieldMap, err := json.Marshal(in.FieldMap)
	if err != nil {
		return Connector{}, err
	}
	optionsJSON, err := json.Marshal(in.Options)
	if err != nil {
		return Connector{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO connectors(
		id, name, kind, host, port, database_name, username, secret_cipher, path,
		ssl_mode, query_text, query_limit, timeout_seconds, status, field_map_json, options_json,
		created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?)`,
		id, in.Name, in.Kind, in.Host, in.Port, in.Database, in.Username, cipher,
		in.Path, in.SSLMode, in.Query, in.QueryLimit, in.TimeoutSeconds, in.Status,
		string(fieldMap), string(optionsJSON), actorID, now, now); err != nil {
		return Connector{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "connector.created",
		ResourceType: "connector", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": in.Name, "kind": in.Kind},
	}); err != nil {
		return Connector{}, err
	}
	if err := tx.Commit(); err != nil {
		return Connector{}, err
	}
	return s.GetConnector(ctx, id)
}

func (s *Store) ListConnectors(ctx context.Context) ([]Connector, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, kind, host, port, database_name,
		username, secret_cipher IS NOT NULL, path, ssl_mode, query_text, query_limit,
		timeout_seconds, status, COALESCE(last_test_at,''), COALESCE(last_test_status,''),
		COALESCE(last_test_error,''), COALESCE(schema_fingerprint,''), field_map_json,
		schema_drift, COALESCE(last_health_at,''), health_status, COALESCE(health_error,''),
		health_fail_count, COALESCE(drift_detected_at,''), COALESCE(created_by,''),
		created_at, updated_at, options_json
		FROM connectors ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Connector{}
	for rows.Next() {
		item, err := scanConnector(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetConnector(ctx context.Context, id string) (Connector, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, name, kind, host, port, database_name,
		username, secret_cipher IS NOT NULL, path, ssl_mode, query_text, query_limit,
		timeout_seconds, status, COALESCE(last_test_at,''), COALESCE(last_test_status,''),
		COALESCE(last_test_error,''), COALESCE(schema_fingerprint,''), field_map_json,
		schema_drift, COALESCE(last_health_at,''), health_status, COALESCE(health_error,''),
		health_fail_count, COALESCE(drift_detected_at,''), COALESCE(created_by,''),
		created_at, updated_at, options_json
		FROM connectors WHERE id = ?`, id)
	return scanConnector(row)
}

func (s *Store) UpdateConnector(ctx context.Context, id string, in ConnectorInput, actorID, ip string) (Connector, error) {
	in, err := normalizeConnectorInput(in)
	if err != nil {
		return Connector{}, err
	}
	var currentCipher string
	if err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(secret_cipher,'') FROM connectors WHERE id = ?`, id).Scan(&currentCipher); err != nil {
		return Connector{}, err
	}
	cipher := currentCipher
	if in.ClearSecret {
		cipher = ""
	} else if in.Password != "" {
		cipher, err = secretbox.Seal(s.secretKey, in.Password)
		if err != nil {
			return Connector{}, err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Connector{}, err
	}
	defer tx.Rollback()
	fieldMap, err := json.Marshal(in.FieldMap)
	if err != nil {
		return Connector{}, err
	}
	optionsJSON, err := json.Marshal(in.Options)
	if err != nil {
		return Connector{}, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE connectors SET name = ?, kind = ?, host = ?,
		port = ?, database_name = ?, username = ?, secret_cipher = NULLIF(?, ''), path = ?,
		ssl_mode = ?, query_text = ?, query_limit = ?, timeout_seconds = ?, status = ?,
		field_map_json = ?, options_json = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.Kind, in.Host, in.Port, in.Database, in.Username, cipher, in.Path,
		in.SSLMode, in.Query, in.QueryLimit, in.TimeoutSeconds, in.Status,
		string(fieldMap), string(optionsJSON), Now(), id)
	if err != nil {
		return Connector{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Connector{}, sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "connector.updated",
		ResourceType: "connector", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"name": in.Name, "kind": in.Kind, "status": in.Status},
	}); err != nil {
		return Connector{}, err
	}
	if err := tx.Commit(); err != nil {
		return Connector{}, err
	}
	return s.GetConnector(ctx, id)
}

func (s *Store) DeleteConnector(ctx context.Context, id, actorID, ip string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM connectors WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "connector.deleted",
		ResourceType: "connector", ResourceID: id, SourceIP: ip,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// ConnectorConfig returns the runtime config, stored query and decrypted password.
func (s *Store) ConnectorConfig(ctx context.Context, id string) (connector.Config, string, error) {
	var cfg connector.Config
	var cipher, kind, query, optionsJSON string
	var timeout int
	err := s.db.QueryRowContext(ctx, `SELECT kind, host, port, database_name, username,
		COALESCE(secret_cipher,''), path, ssl_mode, timeout_seconds, query_text,
		COALESCE(options_json,'{}')
		FROM connectors WHERE id = ?`, id).
		Scan(&kind, &cfg.Host, &cfg.Port, &cfg.Database, &cfg.Username, &cipher,
			&cfg.Path, &cfg.SSLMode, &timeout, &query, &optionsJSON)
	if err != nil {
		return cfg, "", err
	}
	cfg.Kind = kind
	cfg.Timeout = time.Duration(timeout) * time.Second
	cfg.Options = map[string]any{}
	_ = json.Unmarshal([]byte(optionsJSON), &cfg.Options)
	if strings.HasPrefix(cfg.Path, "asset:") {
		asset, err := s.GetAsset(ctx, strings.TrimPrefix(cfg.Path, "asset:"))
		if err != nil {
			return cfg, "", err
		}
		cfg.Path = s.AssetFilePath(asset)
	}
	password, err := secretbox.Open(s.secretKey, cipher)
	if err != nil {
		return cfg, "", err
	}
	cfg.Password = password
	return cfg, query, nil
}

func (s *Store) MarkConnectorTest(ctx context.Context, id, status, message, actorID, ip string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE connectors SET last_test_at = ?,
		last_test_status = ?, last_test_error = NULLIF(?, ''), updated_at = ? WHERE id = ?`,
		Now(), status, message, Now(), id); err != nil {
		return err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "connector.tested",
		ResourceType: "connector", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"status": status, "error": message},
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// RecordConnectorFingerprint stores the first schema baseline and flags later
// drift without silently accepting the new schema.
func (s *Store) RecordConnectorFingerprint(ctx context.Context, id, fingerprint string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var baseline string
	var drift int
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(schema_fingerprint,''), schema_drift FROM connectors WHERE id = ?`, id).
		Scan(&baseline, &drift); err != nil {
		return false, err
	}
	now := Now()
	if baseline == "" {
		_, err := tx.ExecContext(ctx, `UPDATE connectors SET schema_fingerprint = ?,
			schema_drift = 0, drift_detected_at = NULL, updated_at = ? WHERE id = ?`,
			fingerprint, now, id)
		if err != nil {
			return false, err
		}
		return false, tx.Commit()
	}
	if baseline == fingerprint {
		_, err := tx.ExecContext(ctx, `UPDATE connectors SET schema_drift = 0,
			drift_detected_at = NULL, updated_at = ? WHERE id = ?`, now, id)
		if err != nil {
			return false, err
		}
		return false, tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `UPDATE connectors SET schema_drift = 1,
		drift_detected_at = COALESCE(drift_detected_at, ?), updated_at = ? WHERE id = ?`,
		now, now, id); err != nil {
		return false, err
	}
	if drift == 0 {
		if err := s.WriteAudit(ctx, tx, AuditEvent{
			ActorType: "system", Action: "connector.drift_detected",
			ResourceType: "connector", ResourceID: id,
			Metadata: map[string]any{"fingerprint": fingerprint, "baseline": baseline},
		}); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) AcceptConnectorSchema(ctx context.Context, id, fingerprint, actorID, ip string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE connectors SET schema_fingerprint = ?,
		schema_drift = 0, drift_detected_at = NULL, updated_at = ? WHERE id = ?`,
		fingerprint, Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "connector.schema_accepted",
		ResourceType: "connector", ResourceID: id, SourceIP: ip,
		Metadata: map[string]any{"fingerprint": fingerprint},
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// RecordConnectorHealth stores background health state and audits transitions.
func (s *Store) RecordConnectorHealth(ctx context.Context, id, status, message string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var previous string
	if err := tx.QueryRowContext(ctx,
		`SELECT health_status FROM connectors WHERE id = ?`, id).Scan(&previous); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE connectors SET last_health_at = ?,
		health_status = ?, health_error = NULLIF(?, ''),
		health_fail_count = CASE WHEN ? = 'failed' THEN health_fail_count + 1 ELSE 0 END,
		updated_at = ? WHERE id = ?`, Now(), status, message, status, Now(), id); err != nil {
		return err
	}
	action := ""
	switch {
	case status == "failed" && previous != "failed":
		action = "connector.health_failed"
	case status == "ok" && previous == "failed":
		action = "connector.health_recovered"
	}
	if action != "" {
		if err := s.WriteAudit(ctx, tx, AuditEvent{
			ActorType: "system", Action: action,
			ResourceType: "connector", ResourceID: id,
			Metadata: map[string]any{"error": message},
		}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanConnector(row printerScanner) (Connector, error) {
	var item Connector
	var hasSecret, drift int
	var fieldMapJSON, optionsJSON string
	if err := row.Scan(&item.ID, &item.Name, &item.Kind, &item.Host, &item.Port,
		&item.Database, &item.Username, &hasSecret, &item.Path, &item.SSLMode,
		&item.Query, &item.QueryLimit, &item.TimeoutSeconds, &item.Status,
		&item.LastTestAt, &item.LastTestStatus, &item.LastTestError,
		&item.SchemaFingerprint, &fieldMapJSON, &drift, &item.LastHealthAt,
		&item.HealthStatus, &item.HealthError, &item.HealthFailCount,
		&item.DriftDetectedAt, &item.CreatedBy, &item.CreatedAt, &item.UpdatedAt,
		&optionsJSON); err != nil {
		return Connector{}, err
	}
	item.HasSecret = hasSecret == 1
	item.SchemaDrift = drift == 1
	item.FieldMap = map[string]string{}
	_ = json.Unmarshal([]byte(fieldMapJSON), &item.FieldMap)
	item.Options = map[string]any{}
	_ = json.Unmarshal([]byte(optionsJSON), &item.Options)
	return item, nil
}
