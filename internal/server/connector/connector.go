// Package connector runs read-only SQL previews for the data wizard.
package connector

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	mysql "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "github.com/microsoft/go-mssqldb"
	_ "modernc.org/sqlite"
)

type Config struct {
	Kind     string
	Host     string
	Port     int
	Database string
	Username string
	Password string
	Path     string
	SSLMode  string
	Options  map[string]any
	Timeout  time.Duration
}

type Column struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
}

type Preview struct {
	Columns     []Column         `json:"columns"`
	Rows        []map[string]any `json:"rows"`
	RowCount    int              `json:"rowCount"`
	Truncated   bool             `json:"truncated"`
	Fingerprint string           `json:"fingerprint"`
	ElapsedMS   int64            `json:"elapsedMs"`
	SchemaDrift bool             `json:"schemaDrift,omitempty"`
}

type Table struct {
	Schema  string   `json:"schema"`
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Columns []Column `json:"columns"`
}

const (
	maxPreviewRows = 5000
	maxValueBytes  = 256 << 10
)

var forbiddenWords = regexp.MustCompile(`\b(insert|update|delete|merge|drop|alter|create|truncate|grant|revoke|exec|execute|call|copy|vacuum|attach|detach|pragma|into|lock|unlock)\b`)

func ValidateQuery(query string) error {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return fmt.Errorf("query is required")
	}
	masked := maskSQL(trimmed)
	lower := strings.ToLower(masked)
	if i := strings.Index(lower, ";"); i >= 0 {
		if strings.TrimSpace(lower[i+1:]) != "" {
			return fmt.Errorf("only one SQL statement is allowed")
		}
		lower = lower[:i]
	}
	lower = strings.TrimSpace(lower)
	if !strings.HasPrefix(lower, "select") && !strings.HasPrefix(lower, "with") {
		return fmt.Errorf("only SELECT queries are allowed")
	}
	if loc := forbiddenWords.FindStringIndex(lower); loc != nil {
		return fmt.Errorf("query contains a forbidden SQL keyword: %s", strings.TrimSpace(lower[loc[0]:loc[1]]))
	}
	return nil
}

func Test(ctx context.Context, cfg Config) error {
	switch strings.ToLower(strings.TrimSpace(cfg.Kind)) {
	case "csv", "json", "xlsx", "excel", "access", "accdb", "mdb":
		_, err := previewFile(cfg, "", 1)
		return err
	case "http", "rest", "restapi":
		return testHTTP(ctx, cfg)
	case "sidecar", "pack":
		return testSidecar(ctx, cfg)
	}
	return testSQL(ctx, cfg)
}

func testSQL(ctx context.Context, cfg Config) error {
	db, err := open(cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	timeout := cfg.Timeout
	if timeout <= 0 || timeout > 60*time.Second {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return db.PingContext(ctx)
}

func RunPreview(ctx context.Context, cfg Config, query string, limit int) (*Preview, error) {
	return RunPreviewParams(ctx, cfg, query, limit, nil)
}

// RunPreviewParams runs a preview with named SQL parameters. Queries may use
// :name placeholders; values are bound through the driver, never concatenated.
func RunPreviewParams(ctx context.Context, cfg Config, query string, limit int, params map[string]string) (*Preview, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Kind)) {
	case "csv", "json", "xlsx", "excel", "access", "accdb", "mdb":
		if len(params) > 0 {
			return nil, fmt.Errorf("query parameters are only supported for SQL connectors")
		}
		return previewFile(cfg, query, limit)
	case "http", "rest", "restapi":
		if len(params) > 0 {
			return nil, fmt.Errorf("query parameters are only supported for SQL connectors")
		}
		return previewHTTP(ctx, cfg, query, limit)
	case "sidecar", "pack":
		return previewSidecar(ctx, cfg, query, limit, params)
	}
	return previewSQL(ctx, cfg, query, limit, params)
}

// BindNamedParams replaces :name placeholders with driver placeholders and
// returns the matching argument values in order.
func BindNamedParams(kind, query string, params map[string]string) (string, []any, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	var b strings.Builder
	args := make([]any, 0, len(params))
	for i := 0; i < len(query); {
		c := query[i]
		if c == '\'' || c == '"' || c == '`' {
			quote := c
			b.WriteByte(c)
			i++
			for i < len(query) {
				ch := query[i]
				b.WriteByte(ch)
				i++
				if ch == quote {
					if i < len(query) && query[i] == quote {
						b.WriteByte(query[i])
						i++
						continue
					}
					break
				}
				if ch == '\\' && i < len(query) {
					b.WriteByte(query[i])
					i++
				}
			}
			continue
		}
		if c == '-' && i+1 < len(query) && query[i+1] == '-' {
			for i < len(query) && query[i] != '\n' {
				b.WriteByte(query[i])
				i++
			}
			continue
		}
		if c == '/' && i+1 < len(query) && query[i+1] == '*' {
			b.WriteString("/*")
			i += 2
			for i < len(query) && !(query[i] == '*' && i+1 < len(query) && query[i+1] == '/') {
				b.WriteByte(query[i])
				i++
			}
			if i < len(query) {
				b.WriteString("*/")
				i += 2
			}
			continue
		}
		if c == ':' {
			if i+1 < len(query) && query[i+1] == ':' {
				b.WriteString("::")
				i += 2
				continue
			}
			j := i + 1
			if j < len(query) && (isIdentStart(query[j])) {
				k := j + 1
				for k < len(query) && isIdentPart(query[k]) {
					k++
				}
				name := query[j:k]
				value, ok := params[name]
				if !ok {
					return "", nil, fmt.Errorf("missing query parameter :%s", name)
				}
				args = append(args, value)
				switch kind {
				case "postgres", "postgresql":
					b.WriteString("$" + strconv.Itoa(len(args)))
				case "sqlserver", "mssql":
					b.WriteString("@p" + strconv.Itoa(len(args)))
				default:
					b.WriteByte('?')
				}
				i = k
				continue
			}
		}
		b.WriteByte(c)
		i++
	}
	return b.String(), args, nil
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

func previewSQL(ctx context.Context, cfg Config, query string, limit int, params map[string]string) (*Preview, error) {
	bound, args, err := BindNamedParams(cfg.Kind, query, params)
	if err != nil {
		return nil, err
	}
	query = bound
	if err := ValidateQuery(query); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > maxPreviewRows {
		limit = maxPreviewRows
	}
	timeout := cfg.Timeout
	if timeout <= 0 || timeout > 60*time.Second {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	db, err := open(cfg)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)

	var rows *sql.Rows
	if strings.EqualFold(cfg.Kind, "sqlserver") {
		rows, err = db.QueryContext(ctx, query, args...)
	} else {
		var tx *sql.Tx
		tx, err = db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err == nil {
			defer tx.Rollback()
			rows, err = tx.QueryContext(ctx, query, args...)
		}
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	types, _ := rows.ColumnTypes()
	columns := make([]Column, 0, len(names))
	unique := make([]string, 0, len(names))
	seen := map[string]int{}
	for i, name := range names {
		column := Column{Name: strings.TrimSpace(name), Type: "string"}
		if i < len(types) {
			if t := types[i].DatabaseTypeName(); t != "" {
				column.Type = strings.ToLower(t)
			}
			if nullable, ok := types[i].Nullable(); ok {
				column.Nullable = nullable
			}
		}
		if column.Name == "" {
			column.Name = "column_" + strconv.Itoa(i+1)
		}
		key := strings.ToLower(column.Name)
		if n := seen[key]; n > 0 {
			column.Name = column.Name + "_" + strconv.Itoa(n+1)
		}
		seen[key]++
		unique = append(unique, column.Name)
		columns = append(columns, column)
	}

	start := time.Now()
	out := &Preview{Columns: columns, Rows: []map[string]any{}, Fingerprint: fingerprint(columns)}
	for rows.Next() {
		values := make([]any, len(names))
		ptrs := make([]any, len(names))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(map[string]any, len(names))
		for i, value := range values {
			row[unique[i]] = normalizeValue(value)
		}
		out.Rows = append(out.Rows, row)
		if len(out.Rows) >= limit {
			out.Truncated = true
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out.Rows) < limit {
		out.Truncated = false
	}
	out.RowCount = len(out.Rows)
	out.ElapsedMS = time.Since(start).Milliseconds()
	return out, nil
}

func open(cfg Config) (*sql.DB, error) {
	driver, dsn, err := DSN(cfg)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(5 * time.Minute)
	return db, nil
}

func registerMySQLTLS(rootPath, serverName string) (string, error) {
	pem, err := os.ReadFile(rootPath)
	if err != nil {
		return "", fmt.Errorf("read sslRootCert: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return "", fmt.Errorf("sslRootCert contains no valid PEM certificates")
	}
	sum := sha256.Sum256([]byte(rootPath + "\x00" + serverName))
	name := "sld-" + hex.EncodeToString(sum[:8])
	if err := mysql.RegisterTLSConfig(name, &tls.Config{
		RootCAs:    pool,
		ServerName: serverName,
		MinVersion: tls.VersionTLS12,
	}); err != nil {
		return "", err
	}
	return name, nil
}

func DSN(cfg Config) (string, string, error) {
	kind := strings.ToLower(strings.TrimSpace(cfg.Kind))
	switch kind {
	case "postgres", "postgresql":
		if strings.TrimSpace(cfg.Host) == "" {
			return "", "", fmt.Errorf("host is required")
		}
		port := cfg.Port
		if port == 0 {
			port = 5432
		}
		u := url.URL{
			Scheme: "postgres",
			User:   url.UserPassword(cfg.Username, cfg.Password),
			Host:   net.JoinHostPort(cfg.Host, strconv.Itoa(port)),
			Path:   "/" + cfg.Database,
		}
		ssl := strings.TrimSpace(cfg.SSLMode)
		if ssl == "" {
			ssl = "prefer"
		}
		q := u.Query()
		q.Set("sslmode", ssl)
		if root := optionString(cfg.Options, "sslRootCert", ""); root != "" {
			q.Set("sslrootcert", root)
		}
		q.Set("connect_timeout", "5")
		u.RawQuery = q.Encode()
		return "pgx", u.String(), nil
	case "mysql", "mariadb":
		if strings.TrimSpace(cfg.Host) == "" {
			return "", "", fmt.Errorf("host is required")
		}
		port := cfg.Port
		if port == 0 {
			port = 3306
		}
		mc := mysql.NewConfig()
		mc.Net = "tcp"
		mc.Addr = net.JoinHostPort(cfg.Host, strconv.Itoa(port))
		mc.User = cfg.Username
		mc.Passwd = cfg.Password
		mc.DBName = cfg.Database
		mc.ParseTime = true
		mc.Timeout = 5 * time.Second
		mc.ReadTimeout = 30 * time.Second
		switch strings.ToLower(strings.TrimSpace(cfg.SSLMode)) {
		case "", "disable", "false":
			mc.TLSConfig = ""
		case "require", "skip-verify", "prefer":
			mc.TLSConfig = "skip-verify"
		case "verify", "verify-full", "true":
			if root := optionString(cfg.Options, "sslRootCert", ""); root != "" {
				name, err := registerMySQLTLS(root, cfg.Host)
				if err != nil {
					return "", "", err
				}
				mc.TLSConfig = name
			} else {
				mc.TLSConfig = "true"
			}
		default:
			return "", "", fmt.Errorf("unsupported mysql ssl mode %q", cfg.SSLMode)
		}
		return "mysql", mc.FormatDSN(), nil
	case "sqlserver", "mssql":
		if strings.TrimSpace(cfg.Host) == "" {
			return "", "", fmt.Errorf("host is required")
		}
		port := cfg.Port
		if port == 0 {
			port = 1433
		}
		u := url.URL{
			Scheme: "sqlserver",
			User:   url.UserPassword(cfg.Username, cfg.Password),
			Host:   net.JoinHostPort(cfg.Host, strconv.Itoa(port)),
			Path:   "/",
		}
		q := u.Query()
		q.Set("database", cfg.Database)
		q.Set("connection timeout", "5")
		q.Set("ApplicationIntent", "ReadOnly")
		switch strings.ToLower(strings.TrimSpace(cfg.SSLMode)) {
		case "disable", "false":
			q.Set("encrypt", "disable")
			q.Set("TrustServerCertificate", "true")
		case "verify", "verify-full":
			q.Set("encrypt", "true")
			q.Set("TrustServerCertificate", "false")
			q.Set("tlsmin", "1.2")
			if ca := optionString(cfg.Options, "sslRootCert", ""); ca != "" {
				q.Set("certificate", ca)
			}
			if name := optionString(cfg.Options, "tlsServerName", ""); name != "" {
				q.Set("hostNameInCertificate", name)
			}
		default:
			q.Set("encrypt", "true")
			q.Set("TrustServerCertificate", "true")
			q.Set("tlsmin", "1.2")
		}
		u.RawQuery = q.Encode()
		return "sqlserver", u.String(), nil
	case "sqlite", "sqlite3":
		path := strings.TrimSpace(cfg.Path)
		if path == "" {
			return "", "", fmt.Errorf("SQLite file path is required")
		}
		if strings.ContainsAny(path, "?") {
			return "", "", fmt.Errorf("SQLite path must not contain ?")
		}
		if !filepath.IsAbs(path) {
			abs, err := filepath.Abs(path)
			if err != nil {
				return "", "", err
			}
			path = abs
		}
		return "sqlite", "file:" + path + "?mode=ro&_pragma=query_only(1)", nil
	default:
		return "", "", fmt.Errorf("unsupported connector kind %q", cfg.Kind)
	}
}

// maskSQL replaces quoted string content so keyword validation cannot be
// fooled by data that happens to contain SQL words.
func maskSQL(query string) string {
	out := []byte(query)
	var quote byte
	for i := 0; i < len(out); i++ {
		ch := out[i]
		if quote == 0 {
			if ch == '\'' || ch == '"' || ch == '`' {
				quote = ch
				out[i] = ' '
			}
			continue
		}
		if ch == quote {
			if i+1 < len(out) && out[i+1] == quote {
				out[i], out[i+1] = ' ', ' '
				i++
				continue
			}
			quote = 0
		}
		out[i] = ' '
	}
	return string(out)
}

func normalizeValue(value any) any {
	switch v := value.(type) {
	case nil:
		return nil
	case []byte:
		text := string(v)
		if len(text) > maxValueBytes {
			text = text[:maxValueBytes] + "… [truncated]"
		}
		return text
	case string:
		if len(v) > maxValueBytes {
			return v[:maxValueBytes] + "… [truncated]"
		}
		return v
	case time.Time:
		return v.UTC().Format(time.RFC3339Nano)
	default:
		return v
	}
}

func fingerprint(columns []Column) string {
	parts := make([]string, 0, len(columns))
	for _, column := range columns {
		parts = append(parts, strings.ToLower(column.Name)+":"+strings.ToLower(column.Type))
	}
	sort.Strings(parts)
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:])
}

// Browse lists tables/views and their columns using read-only metadata queries.
func Browse(ctx context.Context, cfg Config) ([]Table, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Kind)) {
	case "csv", "json", "xlsx", "excel", "access", "accdb", "mdb", "http", "rest", "restapi", "sidecar", "pack":
		return nil, fmt.Errorf("schema browsing is only available for database connectors")
	}
	db, err := open(cfg)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	timeout := cfg.Timeout
	if timeout <= 0 || timeout > 60*time.Second {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	kind := strings.ToLower(strings.TrimSpace(cfg.Kind))
	var tableQuery, columnQuery string
	switch kind {
	case "postgres", "postgresql":
		tableQuery = `SELECT table_schema, table_name, table_type FROM information_schema.tables
			WHERE table_schema NOT IN ('pg_catalog','information_schema')
			ORDER BY table_schema, table_name LIMIT 500`
		columnQuery = `SELECT table_schema, table_name, column_name, data_type, is_nullable
			FROM information_schema.columns
			WHERE table_schema NOT IN ('pg_catalog','information_schema')
			ORDER BY table_schema, table_name, ordinal_position`
	case "mysql", "mariadb":
		tableQuery = `SELECT table_schema, table_name, table_type FROM information_schema.tables
			WHERE table_schema NOT IN ('information_schema','mysql','performance_schema','sys')
			ORDER BY table_schema, table_name LIMIT 500`
		columnQuery = `SELECT table_schema, table_name, column_name, column_type, is_nullable
			FROM information_schema.columns
			WHERE table_schema NOT IN ('information_schema','mysql','performance_schema','sys')
			ORDER BY table_schema, table_name, ordinal_position`
	case "sqlserver", "mssql":
		tableQuery = `SELECT TABLE_SCHEMA, TABLE_NAME, TABLE_TYPE FROM INFORMATION_SCHEMA.TABLES
			ORDER BY TABLE_SCHEMA, TABLE_NAME`
		columnQuery = `SELECT TABLE_SCHEMA, TABLE_NAME, COLUMN_NAME, DATA_TYPE, IS_NULLABLE
			FROM INFORMATION_SCHEMA.COLUMNS
			ORDER BY TABLE_SCHEMA, TABLE_NAME, ORDINAL_POSITION`
	case "sqlite", "sqlite3":
		tableQuery = `SELECT 'main', name, type FROM sqlite_master
			WHERE type IN ('table','view') AND name NOT LIKE 'sqlite_%'
			ORDER BY name LIMIT 500`
		columnQuery = ""
	default:
		return nil, fmt.Errorf("unsupported connector kind %q", cfg.Kind)
	}

	tables := []Table{}
	byKey := map[string]int{}
	rows, err := db.QueryContext(ctx, tableQuery)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var item Table
		if err := rows.Scan(&item.Schema, &item.Name, &item.Type); err != nil {
			rows.Close()
			return nil, err
		}
		item.Type = strings.ToLower(strings.ReplaceAll(item.Type, "BASE TABLE", "table"))
		byKey[item.Schema+"\x00"+item.Name] = len(tables)
		tables = append(tables, item)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	if kind == "sqlite" || kind == "sqlite3" {
		for i := range tables {
			columnRows, err := db.QueryContext(ctx,
				`SELECT name, type, "notnull" FROM pragma_table_info(?)`, tables[i].Name)
			if err != nil {
				return nil, err
			}
			for columnRows.Next() {
				var name, dataType string
				var notNull int
				if err := columnRows.Scan(&name, &dataType, &notNull); err != nil {
					columnRows.Close()
					return nil, err
				}
				tables[i].Columns = append(tables[i].Columns, Column{
					Name: name, Type: strings.ToLower(dataType), Nullable: notNull == 0,
				})
			}
			columnRows.Close()
		}
		return tables, nil
	}

	columnRows, err := db.QueryContext(ctx, columnQuery)
	if err != nil {
		return nil, err
	}
	defer columnRows.Close()
	for columnRows.Next() {
		var schema, table, name, dataType, nullable string
		if err := columnRows.Scan(&schema, &table, &name, &dataType, &nullable); err != nil {
			return nil, err
		}
		if index, ok := byKey[schema+"\x00"+table]; ok {
			tables[index].Columns = append(tables[index].Columns, Column{
				Name: name, Type: strings.ToLower(dataType), Nullable: strings.EqualFold(nullable, "YES"),
			})
		}
	}
	return tables, columnRows.Err()
}
