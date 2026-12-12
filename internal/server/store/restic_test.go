package store

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestParseResticSummary(t *testing.T) {
	output := `{"message_type":"status","percent_done":0.5}
{"message_type":"summary","snapshot_id":"abc123","total_bytes_processed":12345,"data_added":1000,"total_files_processed":7}
`
	summary := parseResticSummary(output)
	if summary.SnapshotID != "abc123" || summary.TotalBytesProcessed != 12345 || summary.DataAdded != 1000 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
}

func TestResticRetentionArgs(t *testing.T) {
	settings := SystemSettings{BackupRetentionDaily: 7, BackupRetentionWeekly: 4, BackupRetentionMonthly: 12}
	args := resticRetentionArgs(settings)
	want := []string{"forget", "--prune", "--keep-daily", "7", "--keep-weekly", "4", "--keep-monthly", "12"}
	if len(args) != len(want) {
		t.Fatalf("args = %#v", args)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("args[%d] = %q, want %q", i, args[i], want[i])
		}
	}
	if got := resticRetentionArgs(SystemSettings{}); got != nil {
		t.Fatalf("empty retention args = %#v", got)
	}
}

func TestResticSnapshotIDValidation(t *testing.T) {
	valid := []string{"latest", "deadbeef", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
	for _, value := range valid {
		if !resticSnapshotIDPattern.MatchString(value) {
			t.Fatalf("expected valid snapshot ID %q", value)
		}
	}
	invalid := []string{"", "HEAD", "../etc/passwd", "DEADBEEF", "abc"}
	for _, value := range invalid {
		if resticSnapshotIDPattern.MatchString(value) {
			t.Fatalf("expected invalid snapshot ID %q", value)
		}
	}
}

func TestWriteRestoreBundle(t *testing.T) {
	root := t.TempDir()
	dataRoot := filepath.Join(root, "var", "lib", "sld-network")
	staging := filepath.Join(dataRoot, ".restic-staging")
	if err := os.MkdirAll(filepath.Join(dataRoot, "assets"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(staging, 0o700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(staging, "sld-network.db")
	if err := os.WriteFile(dbPath, []byte("database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataRoot, "assets", "logo.png"), []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataRoot, "secret.key"), []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(root, "restore.tar.gz")
	if err := writeRestoreBundle(root, dbPath, bundle); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(bundle)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	found := map[string]bool{}
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		found[header.Name] = true
	}
	for _, name := range []string{"sld-network.db", "assets/", "assets/logo.png", "secret.key"} {
		if !found[name] {
			t.Fatalf("bundle missing %q; entries: %#v", name, found)
		}
	}
}
