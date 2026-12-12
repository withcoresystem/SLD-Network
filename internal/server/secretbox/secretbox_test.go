package secretbox

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSealOpenAndFileKey(t *testing.T) {
	dir := t.TempDir()
	key, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(key) != 32 {
		t.Fatalf("key length = %d", len(key))
	}
	encoded, err := Seal(key, "s3cret-password")
	if err != nil {
		t.Fatal(err)
	}
	if encoded == "s3cret-password" {
		t.Fatal("secret was not encrypted")
	}
	got, err := Open(key, encoded)
	if err != nil || got != "s3cret-password" {
		t.Fatalf("open: %v %q", err, got)
	}
	again, err := LoadOrCreate(dir)
	if err != nil || string(again) != string(key) {
		t.Fatalf("key was not persisted: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("key mode = %o", info.Mode().Perm())
	}
}
