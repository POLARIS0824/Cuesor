//go:build windows

package engine

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/POLARIS0824/Cuesor/internal/winapi"
)

type procInfo struct {
	parent uint32
	name   string
}

type timedClient struct {
	created uint64
	pid     uint32
}

// earliestClient picks the earliest attached process other than the
// discoverer. AttachConsole adds the persistent discoverer to the client list
// too; a shell opened after the app would otherwise inherit the discoverer's
// lifetime.
func earliestClient(clients []timedClient, discovererPID uint32) (timedClient, bool) {
	var best timedClient
	found := false
	for _, client := range clients {
		if client.pid == discovererPID {
			continue
		}
		if !found || client.created < best.created || (client.created == best.created && client.pid < best.pid) {
			best = client
			found = true
		}
	}
	return best, found
}

// Discover returns the discovered console sessions.
func Discover() ([]ConsoleSession, error) {
	report, err := DiscoverReport()
	if err != nil {
		return nil, err
	}
	return report.Sessions, nil
}

// DiscoverReport finds Windows Terminal consoles and elevated terminals the
// current process cannot attach to.
func DiscoverReport() (DiscoveryReport, error) {
	entries, err := winapi.SnapshotProcesses()
	if err != nil {
		return DiscoveryReport{}, err
	}
	processes := make(map[uint32]procInfo, len(entries))
	for _, entry := range entries {
		processes[entry.PID] = procInfo{parent: entry.ParentPID, name: entry.Name}
	}
	self := uint32(os.Getpid())
	elevated, err := winapi.ProcessElevated(self)
	if err != nil {
		return DiscoveryReport{}, err
	}
	var elevatedTerminalPIDs []uint32
	if !elevated {
		for pid, info := range processes {
			if strings.EqualFold(info.name, "WindowsTerminal.exe") {
				if ok, err := winapi.ProcessElevated(pid); err == nil && ok {
					elevatedTerminalPIDs = append(elevatedTerminalPIDs, pid)
				}
			}
		}
	}
	slices.Sort(elevatedTerminalPIDs)

	var candidates []uint32
	for pid, info := range processes {
		if pid == self {
			continue
		}
		lower := strings.ToLower(info.name)
		switch lower {
		case "cuesor-engine.exe", "cuesor.exe", "openconsole.exe", "conhost.exe", "windowsterminal.exe":
			continue
		}
		knownShell := lower == "nu.exe" || lower == "pwsh.exe" || lower == "powershell.exe" ||
			lower == "cmd.exe" || lower == "bash.exe" || lower == "wsl.exe"
		inTerminal := false
		ancestor := info.parent
		for range 24 {
			previous, ok := processes[ancestor]
			if !ok {
				break
			}
			if strings.EqualFold(previous.name, "WindowsTerminal.exe") {
				inTerminal = true
				break
			}
			if previous.parent == ancestor {
				break
			}
			ancestor = previous.parent
		}
		if knownShell || inTerminal {
			candidates = append(candidates, pid)
		}
	}
	slices.Sort(candidates)

	consoles := make(map[uintptr]struct{})
	var sessions []ConsoleSession
	for _, pid := range candidates {
		if err := winapi.Attach(pid); err != nil {
			continue
		}
		console := uintptr(winapi.ConsoleWindow())
		host := winapi.TerminalHost()
		if _, seen := consoles[console]; seen {
			continue
		}
		consoles[console] = struct{}{}
		if !winapi.IsTerminal(host) {
			continue
		}
		var clients []timedClient
		for _, clientPID := range winapi.ConsoleProcesses() {
			if _, ok := processes[clientPID]; !ok {
				continue
			}
			handle, err := winapi.OpenShellProcess(clientPID)
			if err != nil {
				continue
			}
			created, err := winapi.CreatedAt(handle)
			_ = windows.CloseHandle(handle)
			if err != nil {
				continue
			}
			clients = append(clients, timedClient{created: created, pid: clientPID})
		}
		if root, ok := earliestClient(clients, self); ok {
			sessions = append(sessions, ConsoleSession{
				ShellPID: root.pid,
				Created:  root.created,
				Shell:    processes[root.pid].name,
				Console:  console,
				Terminal: uintptr(host),
			})
		}
	}
	winapi.FreeConsole()
	slices.SortFunc(sessions, func(a, b ConsoleSession) int {
		return cmp.Compare(a.ShellPID, b.ShellPID)
	})
	return DiscoveryReport{
		Sessions:             normalizeSession(sessions),
		ElevatedTerminalPIDs: normalizeUint32(elevatedTerminalPIDs),
	}, nil
}

func readyEventName(identity string, console uintptr, created uint64) string {
	return fmt.Sprintf(`Local\Cuesor-auto-%s-%d-%d-ready`, identity, console, created)
}

func readyName(session ConsoleSession) (string, error) {
	identity, err := winapi.Identity()
	if err != nil {
		return "", err
	}
	return readyEventName(identity, session.Console, session.Created), nil
}

func isReady(session ConsoleSession) bool {
	name, err := readyName(session)
	if err != nil {
		return false
	}
	handle, err := windows.OpenEvent(windows.SYNCHRONIZE, false, winapi.UTF16Ptr(name))
	if err != nil {
		return false
	}
	_ = windows.CloseHandle(handle)
	return true
}

func checkedProcess(pid uint32, created uint64) (windows.Handle, error) {
	handle, err := winapi.OpenShellProcess(pid)
	if err != nil {
		return 0, err
	}
	actual, err := winapi.CreatedAt(handle)
	if err != nil {
		_ = windows.CloseHandle(handle)
		return 0, err
	}
	if actual != created {
		_ = windows.CloseHandle(handle)
		return 0, errors.New("process identity changed")
	}
	return handle, nil
}

// takeWorkerError consumes the single failure report a worker may write.
func takeWorkerError(directory string, controllerPID uint32) string {
	path := filepath.Join(directory, "last-worker-error.json")
	taken := filepath.Join(directory, fmt.Sprintf("last-worker-error.%d.taken", os.Getpid()))
	_ = os.Remove(taken)
	if err := os.Rename(path, taken); err != nil {
		return ""
	}
	bytes, err := os.ReadFile(taken)
	_ = os.Remove(taken)
	if err != nil {
		return ""
	}
	var value struct {
		ControllerPID *uint64 `json:"controller_pid"`
		Error         *string `json:"error"`
	}
	if err := json.Unmarshal(bytes, &value); err != nil {
		return ""
	}
	if value.ControllerPID == nil || *value.ControllerPID != uint64(controllerPID) || value.Error == nil {
		return ""
	}
	return *value.Error
}

// FreeConsole detaches the calling process from its console.
func FreeConsole() {
	winapi.FreeConsole()
}
