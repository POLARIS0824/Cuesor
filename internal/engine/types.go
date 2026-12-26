//go:build windows

// Package engine discovers Windows Terminal sessions, spawns one hidden
// worker per console, and paints the cursor color that follows the focused
// input method.
package engine

import (
	"crypto/rand"
	"encoding/hex"

	"github.com/POLARIS0824/Cuesor/internal/winapi"
)

const stopNonceBytes = 16

// GenerateStopNonce returns a 128-bit random lowercase hex nonce for a
// controller's named stop event.
func GenerateStopNonce() (string, error) {
	var raw [stopNonceBytes]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

// ValidStopNonce reports whether nonce is a 128-bit lowercase hex string.
func ValidStopNonce(nonce string) bool {
	if len(nonce) != stopNonceBytes*2 {
		return false
	}
	for i := 0; i < len(nonce); i++ {
		c := nonce[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// ConsoleSession identifies one Windows Terminal console and its shell.
type ConsoleSession struct {
	ShellPID uint32  `json:"shell_pid"`
	Created  uint64  `json:"created"`
	Shell    string  `json:"shell"`
	Console  uintptr `json:"console"`
	Terminal uintptr `json:"terminal"`
}

// RuntimeStatus is the controller's report, written to runtime.json and shown
// in the settings window.
type RuntimeStatus struct {
	ControllerPID        uint32           `json:"controller_pid"`
	Sessions             []ConsoleSession `json:"sessions"`
	WorkerPIDs           []uint32         `json:"worker_pids"`
	Errors               []string         `json:"errors"`
	ElevatedTerminalPIDs []uint32         `json:"elevated_terminal_pids"`
}

// DiscoveryReport is what `diagnose` writes.
type DiscoveryReport struct {
	Sessions             []ConsoleSession `json:"sessions"`
	ElevatedTerminalPIDs []uint32         `json:"elevated_terminal_pids"`
}

func normalizeSession(sessions []ConsoleSession) []ConsoleSession {
	if sessions == nil {
		return []ConsoleSession{}
	}
	return sessions
}

func normalizeUint32(values []uint32) []uint32 {
	if values == nil {
		return []uint32{}
	}
	return values
}

func normalizeStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// StopEventName is the named event the app signals on shutdown so workers
// attached to terminals release their cursor colors before the process exits.
func StopEventName(identity, nonce string) string {
	return winapi.KernelObjectNamespacePrefix() + "Cuesor-stop-" + identity + "-" + nonce
}
