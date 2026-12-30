package payload

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRejectUnknownArchive(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "network")
	if Extract([]byte("not an official release"), dir) == nil {
		t.Fatal("unverified archive accepted")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("wrote data before verifying the archive")
	}
}
func TestRuntime(t *testing.T) {
	zipPath := os.Getenv("ET_WINDOWS_ARCHIVE")
	if zipPath == "" {
		t.Skip("set ET_WINDOWS_ARCHIVE to the original Windows ZIP")
	}
	zip, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err = Extract(zip, dir); err != nil {
		t.Fatal(err)
	}
	if err = Verify(dir); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 4 {
		t.Fatalf("expected 4 runtime files, got %d: %v", len(files), err)
	}
	if err = os.WriteFile(filepath.Join(dir, "wintun.dll"), []byte("altered file"), 0600); err != nil {
		t.Fatal(err)
	}
	if Verify(dir) == nil {
		t.Fatal("modified DLL accepted")
	}
}
