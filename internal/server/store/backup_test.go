package store

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestPendingRestoreAndDiscard(t *testing.T) {
	dir := t.TempDir()
	info, err := PendingRestore(dir)
	if err != nil || info.Pending {
		t.Fatalf("empty pending: %+v %v", info, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "restore.pending.tar.gz"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err = PendingRestore(dir)
	if err != nil || !info.Pending || info.Size != 1 || info.StagedAt == "" {
		t.Fatalf("pending: %+v %v", info, err)
	}
	if err := DiscardPendingRestore(dir); err != nil {
		t.Fatal(err)
	}
	info, _ = PendingRestore(dir)
	if info.Pending {
		t.Fatal("pending should be discarded")
	}
}

func TestApplyPendingRestore(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "sld-network.db"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(data, "restore.pending.tar.gz")
	file, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(file)
	tw := tar.NewWriter(gz)
	content := []byte("new")
	if err := tw.WriteHeader(&tar.Header{Name: "sld-network.db", Mode: 0o600, Size: int64(len(content))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ApplyPendingRestore(data); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(data, "sld-network.db"))
	if err != nil || string(raw) != "new" {
		t.Fatalf("restored db = %q, %v", raw, err)
	}
	if _, err := os.Stat(archive); !os.IsNotExist(err) {
		t.Fatal("pending archive should be removed")
	}
}
