//go:build windows

package main

import (
	"strings"
	"testing"

	"github.com/POLARIS0824/Cuesor/internal/engine"
)

func TestParseWorkerArgsAndRunWorkerCommand(t *testing.T) {
	validNonce, err := engine.GenerateStopNonce()
	if err != nil {
		t.Fatalf("GenerateStopNonce: %v", err)
	}

	t.Run("accepts_valid_8_arg_invocation", func(t *testing.T) {
		args := []string{"_auto-worker", "100", "200", `C:\tmp`, "300", "400", "500", validNonce}
		parsed, err := parseWorkerArgs(args)
		if err != nil {
			t.Fatalf("parseWorkerArgs error: %v", err)
		}
		if parsed.ControllerPID != 100 || parsed.Created != 200 || parsed.Directory != `C:\tmp` ||
			parsed.ShellPID != 300 || parsed.ShellCreated != 400 || parsed.Console != 500 ||
			parsed.StopNonce != validNonce {
			t.Fatalf("parsed = %+v", parsed)
		}
	})

	t.Run("rejects_legacy_7_arg_invocation_missing_nonce", func(t *testing.T) {
		legacy := []string{"_auto-worker", "100", "200", `C:\tmp`, "300", "400", "500"}
		if _, err := parseWorkerArgs(legacy); err == nil {
			t.Fatal("parseWorkerArgs accepted legacy 7-arg invocation")
		}
		if code := runWorkerCommand(legacy); code != 1 {
			t.Fatalf("runWorkerCommand(legacy) = %d, want 1", code)
		}
	})

	t.Run("rejects_malformed_stop_nonce", func(t *testing.T) {
		for _, bad := range []string{"", "short", strings.Repeat("A", 32), strings.Repeat("z", 32)} {
			args := []string{"_auto-worker", "100", "200", `C:\tmp`, "300", "400", "500", bad}
			if _, err := parseWorkerArgs(args); err == nil {
				t.Errorf("parseWorkerArgs accepted malformed nonce %q", bad)
			}
			if code := runWorkerCommand(args); code != 1 {
				t.Errorf("runWorkerCommand(malformed nonce %q) = %d, want 1", bad, code)
			}
		}
	})
}
