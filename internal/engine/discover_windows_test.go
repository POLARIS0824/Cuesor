//go:build windows

package engine

import (
	"encoding/json"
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

func TestTakeWorkerErrorRejectsDirectoryJunction(t *testing.T) {
	root := t.TempDir()
	canaryDir := filepath.Join(root, "canary")
	if err := os.MkdirAll(canaryDir, 0o755); err != nil {
		t.Fatal(err)
	}
	report, err := json.Marshal(map[string]any{"controller_pid": 7, "error": "canary-boom"})
	if err != nil {
		t.Fatal(err)
	}
	canaryFile := filepath.Join(canaryDir, "last-worker-error.json")
	if err := os.WriteFile(canaryFile, report, 0o644); err != nil {
		t.Fatal(err)
	}

	junctionDir := filepath.Join(root, "junction-data")
	createDirectoryJunction(t, junctionDir, canaryDir)

	if got := takeWorkerError(junctionDir, 7); got != "" {
		t.Fatalf("takeWorkerError on junction = %q, want empty", got)
	}

	got, err := os.ReadFile(canaryFile)
	if err != nil {
		t.Fatalf("canary file should still exist after rejected junction take: %v", err)
	}
	if string(got) != string(report) {
		t.Fatalf("canary file modified: got %q, want %q", got, report)
	}
	entries, err := os.ReadDir(canaryDir)
	if err != nil {
		t.Fatalf("read canary dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "last-worker-error.json" {
		t.Fatalf("unexpected entries in canary dir: %v", entries)
	}
}

func TestTakeWorkerErrorRejectsFileSymlink(t *testing.T) {
	root := t.TempDir()
	canaryDir := filepath.Join(root, "canary")
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(canaryDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	report, err := json.Marshal(map[string]any{"controller_pid": 7, "error": "symlink-boom"})
	if err != nil {
		t.Fatal(err)
	}
	canaryFile := filepath.Join(canaryDir, "target.json")
	if err := os.WriteFile(canaryFile, report, 0o644); err != nil {
		t.Fatal(err)
	}

	linkPath := filepath.Join(dataDir, "last-worker-error.json")
	if err := os.Symlink(canaryFile, linkPath); err != nil {
		t.Skipf("file symlink creation unavailable without privilege: %v", err)
	}

	if got := takeWorkerError(dataDir, 7); got != "" {
		t.Fatalf("takeWorkerError on file symlink = %q, want empty", got)
	}
	got, err := os.ReadFile(canaryFile)
	if err != nil {
		t.Fatalf("canary target should still exist after rejected symlink take: %v", err)
	}
	if string(got) != string(report) {
		t.Fatalf("canary target modified: got %q, want %q", got, report)
	}
}
