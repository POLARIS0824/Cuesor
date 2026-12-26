//go:build windows

package settings

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func createDirectoryJunction(t *testing.T, linkPath, targetPath string) {
	t.Helper()
	cmd := exec.Command("cmd", "/c", "mklink", "/J", linkPath, targetPath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("mklink /J %q %q failed: %v\n%s", linkPath, targetPath, err, output)
	}
	t.Cleanup(func() {
		_ = os.Remove(linkPath)
	})
}

func TestWriteJSONRejectsDirectoryJunction(t *testing.T) {
	root := t.TempDir()
	canaryDir := filepath.Join(root, "canary")
	if err := os.MkdirAll(canaryDir, 0o755); err != nil {
		t.Fatal(err)
	}
	canaryFile := filepath.Join(canaryDir, "settings.json")
	sentinel := `{"canary":true}`
	if err := os.WriteFile(canaryFile, []byte(sentinel), 0o644); err != nil {
		t.Fatal(err)
	}

	junctionDir := filepath.Join(root, "junction-data")
	createDirectoryJunction(t, junctionDir, canaryDir)

	if err := ValidateDirectory(canaryDir); err != nil {
		t.Fatalf("ValidateDirectory(canaryDir) = %v, want nil", err)
	}
	if err := ValidateDirectory(junctionDir); !errors.Is(err, ErrReparsePoint) {
		t.Fatalf("ValidateDirectory(junctionDir) = %v, want ErrReparsePoint", err)
	}

	if err := WriteJSON(filepath.Join(junctionDir, "settings.json"), Default()); !errors.Is(err, ErrReparsePoint) {
		t.Fatalf("WriteJSON into junction = %v, want ErrReparsePoint", err)
	}
	if err := WriteJSON(filepath.Join(junctionDir, "nested", "new.json"), Default()); !errors.Is(err, ErrReparsePoint) {
		t.Fatalf("WriteJSON into nested path under junction = %v, want ErrReparsePoint", err)
	}

	got, err := os.ReadFile(canaryFile)
	if err != nil {
		t.Fatalf("read canary file: %v", err)
	}
	if string(got) != sentinel {
		t.Fatalf("canary file modified: got %q, want %q", got, sentinel)
	}
	entries, err := os.ReadDir(canaryDir)
	if err != nil {
		t.Fatalf("read canary dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "settings.json" {
		t.Fatalf("unexpected entries in canary dir: %v", entries)
	}
}

func TestWriteJSONRejectsFileSymlink(t *testing.T) {
	root := t.TempDir()
	canaryDir := filepath.Join(root, "canary")
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(canaryDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	canaryFile := filepath.Join(canaryDir, "target.json")
	sentinel := `{"canary":"symlink-target"}`
	if err := os.WriteFile(canaryFile, []byte(sentinel), 0o644); err != nil {
		t.Fatal(err)
	}

	linkPath := filepath.Join(dataDir, "settings.json")
	if err := os.Symlink(canaryFile, linkPath); err != nil {
		t.Skipf("file symlink creation unavailable without privilege: %v", err)
	}

	if err := WriteJSON(linkPath, Default()); !errors.Is(err, ErrReparsePoint) {
		t.Fatalf("WriteJSON on file symlink = %v, want ErrReparsePoint", err)
	}
	got, err := os.ReadFile(canaryFile)
	if err != nil {
		t.Fatalf("read canary file: %v", err)
	}
	if string(got) != sentinel {
		t.Fatalf("canary target modified: got %q, want %q", got, sentinel)
	}
}

func TestWriteJSONCreatesMissingDirectorySafely(t *testing.T) {
	root := t.TempDir()
	targetDir := filepath.Join(root, "a", "b", "c")
	targetPath := filepath.Join(targetDir, "settings.json")

	want := Default()
	want.Enabled = false
	if err := WriteJSON(targetPath, want); err != nil {
		t.Fatalf("WriteJSON into missing nested dir failed: %v", err)
	}
	loaded, err := Load(targetDir)
	if err != nil || loaded != want {
		t.Fatalf("Load = %+v, %v; want %+v", loaded, err, want)
	}
	entries, err := os.ReadDir(targetDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "settings.json" {
		t.Fatalf("unexpected leftover files: %v", entries)
	}
}
