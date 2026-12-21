//go:build windows

package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNewlyOpenedShellDoesNotBindToTheOlderDiscoveryProcess(t *testing.T) {
	root, ok := earliestClient([]timedClient{{100, 7}, {200, 42}}, 7)
	if !ok || root.pid != 42 || root.created != 200 {
		t.Errorf("earliestClient = %+v, %v", root, ok)
	}
	if _, ok := earliestClient([]timedClient{{100, 7}}, 7); ok {
		t.Error("discoverer was chosen as root")
	}
	root, ok = earliestClient([]timedClient{{100, 9}, {100, 4}, {50, 8}}, 7)
	if !ok || root.pid != 8 {
		t.Errorf("earliestClient by creation time = %+v, %v", root, ok)
	}
}

func TestWorkerErrorIsReportedOnceAndCleared(t *testing.T) {
	dir := t.TempDir()
	report, _ := json.Marshal(map[string]any{"controller_pid": 7, "error": "boom"})
	path := filepath.Join(dir, "last-worker-error.json")
	if err := os.WriteFile(path, report, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := takeWorkerError(dir, 7); got != "boom" {
		t.Errorf("first take = %q, want boom", got)
	}
	if got := takeWorkerError(dir, 7); got != "" {
		t.Errorf("second take = %q, want empty", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("error report was not removed")
	}
	stale, _ := json.Marshal(map[string]any{"controller_pid": 9, "error": "old"})
	if err := os.WriteFile(path, stale, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := takeWorkerError(dir, 7); got != "" {
		t.Errorf("stale take = %q, want empty", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("stale report was not removed")
	}
}
