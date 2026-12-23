package connector

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

const maxSourceBytes = 32 << 20

func optionString(opts map[string]any, key, fallback string) string {
	if opts == nil {
		return fallback
	}
	value, ok := opts[key]
	if !ok || value == nil {
		return fallback
	}
	text := strings.TrimSpace(fmt.Sprint(value))
	if text == "" {
		return fallback
	}
	return text
}

func optionBool(opts map[string]any, key string, fallback bool) bool {
	if opts == nil {
		return fallback
	}
	value, ok := opts[key]
	if !ok {
		return fallback
	}
	switch v := value.(type) {
	case bool:
		return v
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(v))
		if err == nil {
			return parsed
		}
	case float64:
		return v != 0
	}
	return fallback
}

func optionStringMap(opts map[string]any, key string) map[string]string {
	out := map[string]string{}
	if opts == nil {
		return out
	}
	value, ok := opts[key]
	if !ok {
		return out
	}
	switch v := value.(type) {
	case map[string]string:
		return v
	case map[string]any:
		for name, item := range v {
			if item != nil {
				out[name] = fmt.Sprint(item)
			}
		}
	case string:
		_ = json.Unmarshal([]byte(v), &out)
	}
	return out
}

func normalizeRowsLimit(limit int) int {
	if limit <= 0 {
		return 100
	}
	if limit > maxPreviewRows {
		return maxPreviewRows
	}
	return limit
}

func previewFile(cfg Config, query string, limit int) (*Preview, error) {
	limit = normalizeRowsLimit(limit)
	start := time.Now()
	kind := strings.ToLower(strings.TrimSpace(cfg.Kind))
	if strings.TrimSpace(cfg.Path) == "" {
		return nil, fmt.Errorf("file path is required")
	}
	info, err := os.Stat(cfg.Path)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxSourceBytes {
		return nil, fmt.Errorf("source file is larger than 32 MB")
	}
	// Access and multi-table/worksheet connectors are materialized into a JSON
	// snapshot in the browser (using the Access parser) and stored as a
	// connector asset. The server reads the normalized snapshot directly.
	if optionBool(cfg.Options, "materialized", false) &&
		(kind == "csv" || kind == "json" || kind == "xlsx" || kind == "excel" || kind == "access" || kind == "accdb" || kind == "mdb") {
		data, err := os.ReadFile(cfg.Path)
		if err != nil {
			return nil, err
		}
		preview, err := previewMaterializedJSON(data, limit)
		if err != nil {
			return nil, err
		}
		preview.ElapsedMS = time.Since(start).Milliseconds()
		return preview, nil
	}
	switch kind {
	case "csv":
		data, err := os.ReadFile(cfg.Path)
		if err != nil {
			return nil, err
		}
		preview, err := previewCSV(data, cfg.Options, limit)
		if err != nil {
			return nil, err
		}
		preview.ElapsedMS = time.Since(start).Milliseconds()
		return preview, nil
	case "json":
		data, err := os.ReadFile(cfg.Path)
		if err != nil {
			return nil, err
		}
		preview, err := previewJSON(data, query, cfg.Options, limit)
		if err != nil {
			return nil, err
		}
		preview.ElapsedMS = time.Since(start).Milliseconds()
		return preview, nil
	case "xlsx", "excel":
		preview, err := previewXLSX(cfg.Path, cfg.Options, limit)
		if err != nil {
			return nil, err
		}
		preview.ElapsedMS = time.Since(start).Milliseconds()
		return preview, nil
	case "access", "accdb", "mdb":
		return nil, fmt.Errorf("Access connectors use a materialized snapshot; re-open the connector and save it again")
	default:
		return nil, fmt.Errorf("unsupported file connector kind %q", cfg.Kind)
	}
}

func previewCSV(data []byte, opts map[string]any, limit int) (*Preview, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	if delimiter := optionString(opts, "delimiter", ","); delimiter != "" {
		reader.Comma = []rune(delimiter)[0]
	}
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	return previewFromGrid(records, optionBool(opts, "hasHeader", true), limit), nil
}

func previewXLSX(path string, opts map[string]any, limit int) (*Preview, error) {
	file, err := excelize.OpenFile(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	sheet := optionString(opts, "sheet", "")
	if sheet == "" {
		sheets := file.GetSheetList()
		if len(sheets) == 0 {
			return nil, fmt.Errorf("workbook has no sheets")
		}
		sheet = sheets[0]
	}
	records, err := file.GetRows(sheet)
	if err != nil {
		return nil, err
	}
	return previewFromGrid(records, optionBool(opts, "hasHeader", true), limit), nil
}

func previewFromGrid(records [][]string, hasHeader bool, limit int) *Preview {
	width := 0
	for _, record := range records {
		if len(record) > width {
			width = len(record)
		}
	}
	headers := make([]string, 0, width)
	start := 0
	if hasHeader && len(records) > 0 {
		headers = append(headers, records[0]...)
		start = 1
	}
	for len(headers) < width {
		headers = append(headers, "column_"+strconv.Itoa(len(headers)+1))
	}
	headers = uniqueHeaders(headers)
	columns := make([]Column, len(headers))
	for i, name := range headers {
		columns[i] = Column{Name: name, Type: "string", Nullable: true}
	}
	rows := make([]map[string]any, 0, limit)
	truncated := false
	for _, record := range records[start:] {
		if len(rows) >= limit {
			truncated = true
			break
		}
		row := make(map[string]any, len(headers))
		for i, name := range headers {
			if i < len(record) {
				row[name] = strings.TrimSpace(record[i])
			} else {
				row[name] = ""
			}
		}
		rows = append(rows, row)
	}
	columns = inferColumns(columns, rows)
	return &Preview{
		Columns: columns, Rows: rows, RowCount: len(rows), Truncated: truncated,
		Fingerprint: fingerprint(columns),
	}
}

func uniqueHeaders(headers []string) []string {
	seen := map[string]int{}
	out := make([]string, len(headers))
	for i, header := range headers {
		name := strings.TrimSpace(header)
		if name == "" {
			name = "column_" + strconv.Itoa(i+1)
		}
		key := strings.ToLower(name)
		if n := seen[key]; n > 0 {
			name = name + "_" + strconv.Itoa(n+1)
		}
		seen[key]++
		out[i] = name
	}
	return out
}

func previewJSON(data []byte, query string, opts map[string]any, limit int) (*Preview, error) {
	var root any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	path := strings.TrimSpace(query)
	if path == "" {
		path = optionString(opts, "jsonPath", "")
	}
	items, err := jsonRows(root, path)
	if err != nil {
		return nil, err
	}
	return previewFromJSONItems(items, limit), nil
}

func jsonRows(root any, path string) ([]any, error) {
	value := root
	if strings.TrimSpace(path) != "" {
		found, ok := jsonPathValue(root, path)
		if !ok {
			return nil, fmt.Errorf("JSON path %q was not found", path)
		}
		value = found
	}
	switch v := value.(type) {
	case []any:
		return v, nil
	case map[string]any:
		for _, key := range []string{"rows", "items", "data", "records", "results", "value"} {
			if candidate, ok := v[key]; ok {
				switch c := candidate.(type) {
				case []any:
					return c, nil
				}
			}
		}
		return []any{v}, nil
	default:
		return []any{v}, nil
	}
}

func jsonPathValue(root any, path string) (any, bool) {
	current := root
	for _, token := range splitJSONPath(path) {
		if token == "" {
			continue
		}
		switch node := current.(type) {
		case map[string]any:
			value, ok := node[token]
			if !ok {
				return nil, false
			}
			current = value
		case []any:
			index, err := strconv.Atoi(token)
			if err != nil || index < 0 || index >= len(node) {
				return nil, false
			}
			current = node[index]
		default:
			return nil, false
		}
	}
	return current, true
}

func splitJSONPath(path string) []string {
	path = strings.TrimSpace(path)
	path = strings.TrimPrefix(path, "$")
	path = strings.TrimPrefix(path, ".")
	path = strings.ReplaceAll(path, "[", ".")
	path = strings.ReplaceAll(path, "]", "")
	path = strings.ReplaceAll(path, "'", "")
	path = strings.ReplaceAll(path, `"`, "")
	return strings.Split(path, ".")
}

func previewFromJSONItems(items []any, limit int) *Preview {
	limit = normalizeRowsLimit(limit)
	rows := make([]map[string]any, 0, limit)
	columnsOrder := []string{}
	seen := map[string]bool{}
	truncated := false
	for _, item := range items {
		if len(rows) >= limit {
			truncated = true
			break
		}
		row := map[string]any{}
		switch v := item.(type) {
		case map[string]any:
			for key, value := range v {
				name := strings.TrimSpace(key)
				if name == "" {
					continue
				}
				row[name] = normalizeJSONValue(value)
				if !seen[name] {
					seen[name] = true
					columnsOrder = append(columnsOrder, name)
				}
			}
		default:
			row["value"] = normalizeJSONValue(v)
			if !seen["value"] {
				seen["value"] = true
				columnsOrder = append(columnsOrder, "value")
			}
		}
		rows = append(rows, row)
	}
	columns := make([]Column, 0, len(columnsOrder))
	for _, name := range columnsOrder {
		columns = append(columns, Column{Name: name, Type: "string", Nullable: true})
	}
	columns = inferColumns(columns, rows)
	return &Preview{
		Columns: columns, Rows: rows, RowCount: len(rows), Truncated: truncated,
		Fingerprint: fingerprint(columns),
	}
}

func previewMaterializedJSON(data []byte, limit int) (*Preview, error) {
	var root any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("materialized snapshot is not valid JSON: %w", err)
	}
	items, err := jsonRows(root, "")
	if err != nil {
		return nil, err
	}
	return previewFromJSONItems(items, limit), nil
}

func normalizeJSONValue(value any) any {
	switch v := value.(type) {
	case nil, string, bool, float64:
		return v
	case map[string]any, []any:
		raw, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprint(v)
		}
		return string(raw)
	default:
		return fmt.Sprint(v)
	}
}

func inferColumns(columns []Column, rows []map[string]any) []Column {
	for i := range columns {
		kind := ""
		for _, row := range rows {
			value, ok := row[columns[i].Name]
			if !ok || value == nil {
				continue
			}
			next := valueKind(value)
			if next == "" {
				continue
			}
			if kind == "" {
				kind = next
			} else if kind != next {
				kind = "string"
				break
			}
		}
		if kind != "" {
			columns[i].Type = kind
		}
	}
	return columns
}

func valueKind(value any) string {
	switch v := value.(type) {
	case bool:
		return "bool"
	case int, int64:
		return "int"
	case float64:
		if v == float64(int64(v)) {
			return "int"
		}
		return "decimal"
	case string:
		text := strings.TrimSpace(v)
		if text == "" {
			return ""
		}
		if len(text) > 1 && text[0] == '0' && text[1] >= '0' && text[1] <= '9' {
			return "string"
		}
		if _, err := strconv.ParseInt(text, 10, 64); err == nil {
			return "int"
		}
		if _, err := strconv.ParseFloat(text, 64); err == nil {
			return "decimal"
		}
		if _, err := strconv.ParseBool(text); err == nil {
			return "bool"
		}
		return "string"
	}
	return ""
}

func httpTimeout(cfg Config) time.Duration {
	timeout := cfg.Timeout
	if timeout <= 0 || timeout > 60*time.Second {
		timeout = 15 * time.Second
	}
	return timeout
}

func httpTargetURL(cfg Config) (string, error) {
	path := strings.TrimSpace(cfg.Path)
	host := strings.TrimSpace(cfg.Host)
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path, nil
	}
	if strings.HasPrefix(host, "http://") || strings.HasPrefix(host, "https://") {
		return strings.TrimRight(host, "/") + "/" + strings.TrimLeft(path, "/"), nil
	}
	return "", fmt.Errorf("HTTP connector needs an http:// or https:// base URL")
}

func httpClient(cfg Config) (*http.Client, error) {
	caPath := optionString(cfg.Options, "caCert", "")
	clientCert := optionString(cfg.Options, "clientCert", "")
	clientKey := optionString(cfg.Options, "clientKey", "")
	if caPath == "" && clientCert == "" && clientKey == "" && !optionBool(cfg.Options, "insecureSkipVerify", false) {
		return http.DefaultClient, nil
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if optionBool(cfg.Options, "insecureSkipVerify", false) {
		tlsConfig.InsecureSkipVerify = true
	}
	if serverName := optionString(cfg.Options, "tlsServerName", ""); serverName != "" {
		tlsConfig.ServerName = serverName
	}
	if caPath != "" {
		pem, err := os.ReadFile(caPath)
		if err != nil {
			return nil, fmt.Errorf("read caCert: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("caCert contains no valid PEM certificates")
		}
		tlsConfig.RootCAs = pool
	}
	if clientCert != "" || clientKey != "" {
		if clientCert == "" || clientKey == "" {
			return nil, fmt.Errorf("clientCert and clientKey must be set together")
		}
		cert, err := tls.LoadX509KeyPair(clientCert, clientKey)
		if err != nil {
			return nil, fmt.Errorf("load client certificate: %w", err)
		}
		tlsConfig.Certificates = []tls.Certificate{cert}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = tlsConfig
	return &http.Client{Transport: transport}, nil
}

func doHTTP(ctx context.Context, cfg Config, method, target, body string) (*http.Response, error) {
	timeout := httpTimeout(cfg)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		cancel()
		return nil, err
	}
	client, err := httpClient(cfg)
	if err != nil {
		cancel()
		return nil, err
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, value := range optionStringMap(cfg.Options, "headers") {
		req.Header.Set(name, value)
	}
	auth := strings.ToLower(optionString(cfg.Options, "auth", "none"))
	switch auth {
	case "bearer", "token":
		if cfg.Password != "" {
			req.Header.Set("Authorization", "Bearer "+cfg.Password)
		}
	case "basic":
		req.SetBasicAuth(cfg.Username, cfg.Password)
	case "apikey", "api-key":
		header := optionString(cfg.Options, "apiKeyHeader", "X-API-Key")
		if cfg.Password != "" {
			req.Header.Set(header, cfg.Password)
		}
	default:
		if (cfg.Kind == "sidecar" || cfg.Kind == "pack") && cfg.Password != "" {
			req.Header.Set("Authorization", "Bearer "+cfg.Password)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		cancel()
		return nil, err
	}
	resp.Body = &cancelReadCloser{ReadCloser: resp.Body, cancel: cancel}
	return resp, nil
}

type cancelReadCloser struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (c *cancelReadCloser) Close() error {
	err := c.ReadCloser.Close()
	c.cancel()
	return err
}

func readHTTPBody(resp *http.Response) ([]byte, error) {
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSourceBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxSourceBytes {
		return nil, fmt.Errorf("HTTP response is larger than 32 MB")
	}
	return body, nil
}

func testHTTP(ctx context.Context, cfg Config) error {
	target, err := httpTargetURL(cfg)
	if err != nil {
		return err
	}
	method := strings.ToUpper(optionString(cfg.Options, "method", http.MethodGet))
	body := optionString(cfg.Options, "body", "")
	resp, err := doHTTP(ctx, cfg, method, target, body)
	if err != nil {
		return err
	}
	_, err = readHTTPBody(resp)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return err
}

func previewHTTP(ctx context.Context, cfg Config, query string, limit int) (*Preview, error) {
	limit = normalizeRowsLimit(limit)
	start := time.Now()
	target, err := httpTargetURL(cfg)
	if err != nil {
		return nil, err
	}
	method := strings.ToUpper(optionString(cfg.Options, "method", http.MethodGet))
	body := optionString(cfg.Options, "body", "")
	resp, err := doHTTP(ctx, cfg, method, target, body)
	if err != nil {
		return nil, err
	}
	raw, readErr := readHTTPBody(resp)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if readErr != nil {
		return nil, readErr
	}
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("response is not JSON: %w", err)
	}
	path := strings.TrimSpace(query)
	if path == "" {
		path = optionString(cfg.Options, "jsonPath", "")
	}
	items, err := jsonRows(root, path)
	if err != nil {
		return nil, err
	}
	preview := previewFromJSONItems(items, limit)
	preview.ElapsedMS = time.Since(start).Milliseconds()
	return preview, nil
}

func sidecarBase(cfg Config) (string, error) {
	base := strings.TrimSpace(cfg.Host)
	if base == "" {
		base = strings.TrimSpace(cfg.Path)
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		return "", fmt.Errorf("sidecar pack needs an http:// or https:// base URL")
	}
	return strings.TrimRight(base, "/"), nil
}

func testSidecar(ctx context.Context, cfg Config) error {
	base, err := sidecarBase(cfg)
	if err != nil {
		return err
	}
	path := optionString(cfg.Options, "healthPath", "/health")
	resp, err := doHTTP(ctx, cfg, http.MethodGet, base+path, "")
	if err != nil {
		return err
	}
	_, readErr := readHTTPBody(resp)
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return readErr
	}
	if resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("sidecar health returned HTTP %d", resp.StatusCode)
	}
	payload, _ := json.Marshal(map[string]any{"config": cfg.Options})
	resp, err = doHTTP(ctx, cfg, http.MethodPost, base+"/test", string(payload))
	if err != nil {
		return err
	}
	_, readErr = readHTTPBody(resp)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("sidecar test returned HTTP %d", resp.StatusCode)
	}
	return readErr
}

func previewSidecar(ctx context.Context, cfg Config, query string, limit int, params map[string]string) (*Preview, error) {
	limit = normalizeRowsLimit(limit)
	start := time.Now()
	base, err := sidecarBase(cfg)
	if err != nil {
		return nil, err
	}
	path := optionString(cfg.Options, "previewPath", "/preview")
	payload, err := json.Marshal(map[string]any{
		"config": cfg.Options, "query": query, "limit": limit, "params": params,
	})
	if err != nil {
		return nil, err
	}
	resp, err := doHTTP(ctx, cfg, http.MethodPost, base+path, string(payload))
	if err != nil {
		return nil, err
	}
	raw, readErr := readHTTPBody(resp)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("sidecar preview returned HTTP %d", resp.StatusCode)
	}
	if readErr != nil {
		return nil, readErr
	}
	var preview Preview
	if err := json.Unmarshal(raw, &preview); err == nil && len(preview.Columns) > 0 {
		if preview.Rows == nil {
			preview.Rows = []map[string]any{}
		}
		preview.RowCount = len(preview.Rows)
		if preview.Fingerprint == "" {
			preview.Fingerprint = fingerprint(preview.Columns)
		}
		preview.ElapsedMS = time.Since(start).Milliseconds()
		return &preview, nil
	}
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("sidecar response is neither a preview nor JSON rows: %w", err)
	}
	items, err := jsonRows(root, query)
	if err != nil {
		return nil, err
	}
	result := previewFromJSONItems(items, limit)
	result.ElapsedMS = time.Since(start).Milliseconds()
	return result, nil
}
