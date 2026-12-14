package upload

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSnapshot(t *testing.T) {
	root := t.TempDir()
	write(t, root, "README.md", "hello")
	write(t, root, "src/main.go", "package main")
	write(t, root, ".git/config", "git")
	write(t, root, "node_modules/dep/index.js", "dep")
	write(t, root, ".dev/registry.db", "state")
	write(t, root, ".env", "SECRET=x")
	write(t, root, ".env.local", "SECRET=y")
	write(t, root, "target/debug/bin", "bin")

	files, err := Snapshot(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("got %d files, want 2", len(files))
	}
	if files[0].Path != "README.md" || files[1].Path != "src/main.go" {
		t.Fatalf("paths = %q, %q", files[0].Path, files[1].Path)
	}
	sum := sha256.Sum256([]byte("hello"))
	if files[0].SHA256 != hex.EncodeToString(sum[:]) {
		t.Errorf("sha256 = %s", files[0].SHA256)
	}
}

func TestSnapshotSkipsSymlinks(t *testing.T) {
	root := t.TempDir()
	write(t, root, "real.txt", "x")
	if err := os.Symlink("real.txt", filepath.Join(root, "link.txt")); err != nil {
		t.Skip("symlinks unavailable")
	}
	files, err := Snapshot(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "real.txt" {
		t.Fatalf("got %+v", files)
	}
}

func TestSnapshotCaps(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < MaxFiles+1; i++ {
		write(t, root, fmt.Sprintf("f%04d.txt", i), "x")
	}
	if _, err := Snapshot(root); err == nil {
		t.Error("want file-count cap error")
	}

	big := t.TempDir()
	write(t, big, "big.bin", string(make([]byte, MaxBytes+1)))
	if _, err := Snapshot(big); err == nil {
		t.Error("want byte cap error")
	}
}

func TestSnapshotEmpty(t *testing.T) {
	if _, err := Snapshot(t.TempDir()); err == nil {
		t.Error("want error for empty directory")
	}
	if _, err := Snapshot(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("want error for missing directory")
	}
}
