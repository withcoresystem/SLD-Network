package connector

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func testSQLite(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "source.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE items(id INTEGER PRIMARY KEY, name TEXT NOT NULL, qty INTEGER, price NUMERIC)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO items(name, qty, price) VALUES ('alpha', 2, 10.50), ('beta', 3, 4.25)`); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSQLitePreviewAndValidation(t *testing.T) {
	path := testSQLite(t)
	cfg := Config{Kind: "sqlite", Path: path, Timeout: 5 * time.Second}
	if err := Test(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	preview, err := RunPreview(context.Background(), cfg, `SELECT id, name, qty, price FROM items ORDER BY id`, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Columns) != 4 || preview.Columns[1].Name != "name" {
		t.Fatalf("columns: %+v", preview.Columns)
	}
	if preview.RowCount != 1 || !preview.Truncated || preview.Fingerprint == "" {
		t.Fatalf("preview: %+v", preview)
	}
	if preview.Rows[0]["name"] != "alpha" {
		t.Fatalf("row: %+v", preview.Rows[0])
	}
	if _, err := RunPreview(context.Background(), cfg, `INSERT INTO items(name) VALUES ('x')`, 10); err == nil {
		t.Fatal("insert should be rejected")
	}
	if _, err := RunPreview(context.Background(), cfg, `SELECT * FROM items; DELETE FROM items`, 10); err == nil {
		t.Fatal("multiple statements should be rejected")
	}
	if err := ValidateQuery(`SELECT 'delete from items' AS note`); err != nil {
		t.Fatalf("quoted keyword should be allowed: %v", err)
	}
	if err := ValidateQuery(`SELECT * FROM items;`); err != nil {
		t.Fatalf("trailing semicolon: %v", err)
	}
	tables, err := Browse(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 1 || tables[0].Name != "items" || len(tables[0].Columns) != 4 {
		t.Fatalf("browse: %+v", tables)
	}
	if tables[0].Columns[1].Name != "name" || tables[0].Columns[1].Nullable {
		t.Fatalf("columns: %+v", tables[0].Columns)
	}
}

func TestDSNBuilders(t *testing.T) {
	driver, pg, err := DSN(Config{Kind: "postgres", Host: "db", Port: 5433, Database: "sld", Username: "u", Password: "p", SSLMode: "require"})
	if err != nil || driver != "pgx" || !strings.Contains(pg, "sslmode=require") || !strings.Contains(pg, "db:5433") {
		t.Fatalf("postgres dsn: %v %s %s", err, driver, pg)
	}
	driver, my, err := DSN(Config{Kind: "mysql", Host: "db", Port: 3307, Database: "sld", Username: "u", Password: "p"})
	if err != nil || driver != "mysql" || !strings.Contains(my, "tcp(db:3307)") {
		t.Fatalf("mysql dsn: %v %s %s", err, driver, my)
	}
	driver, ms, err := DSN(Config{Kind: "sqlserver", Host: "db", Database: "sld", Username: "u", Password: "p"})
	if err != nil || driver != "sqlserver" || !strings.Contains(ms, "ApplicationIntent=ReadOnly") {
		t.Fatalf("sqlserver dsn: %v %s %s", err, driver, ms)
	}
	driver, msTLS, err := DSN(Config{Kind: "sqlserver", Host: "db", Database: "sld", Username: "u", Password: "p",
		SSLMode: "verify-full", Options: map[string]any{"sslRootCert": "/tmp/ca.pem", "tlsServerName": "db.example"}})
	if err != nil || driver != "sqlserver" || !strings.Contains(msTLS, "encrypt=true") ||
		!strings.Contains(msTLS, "TrustServerCertificate=false") || !strings.Contains(msTLS, "certificate=") ||
		!strings.Contains(msTLS, "hostNameInCertificate=db.example") {
		t.Fatalf("sqlserver tls dsn: %v %s %s", err, driver, msTLS)
	}
	if _, _, err := DSN(Config{Kind: "oracle"}); err == nil {
		t.Fatal("unsupported kind should fail")
	}
}

func TestBindNamedParams(t *testing.T) {
	query := `SELECT * FROM items WHERE sku = :sku AND note <> ':ignored' AND id::text = :id`
	bound, args, err := BindNamedParams("postgres", query, map[string]string{"sku": "SKU-1", "id": "7"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(bound, "sku = $1") || !strings.Contains(bound, "id::text = $2") {
		t.Fatalf("unexpected bound query: %s", bound)
	}
	if len(args) != 2 || args[0] != "SKU-1" || args[1] != "7" {
		t.Fatalf("unexpected args: %#v", args)
	}
	if _, _, err := BindNamedParams("sqlite", query, map[string]string{"sku": "x"}); err == nil {
		t.Fatal("expected missing parameter error")
	}
}

func TestSQLitePreviewWithParams(t *testing.T) {
	path := testSQLite(t)
	cfg := Config{Kind: "sqlite", Path: path, Timeout: 5 * time.Second}
	preview, err := RunPreviewParams(context.Background(), cfg,
		`SELECT name, qty FROM items WHERE name = :name`, 10, map[string]string{"name": "alpha"})
	if err != nil {
		t.Fatal(err)
	}
	if preview.RowCount != 1 || preview.Rows[0]["name"] != "alpha" {
		t.Fatalf("unexpected preview: %+v", preview)
	}
}
