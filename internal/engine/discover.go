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

	"github.com/POLARIS0824/Cuesor/internal/settings"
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

const maxAncestorDepth = 24

type discoveryDeps struct {
	snapshotProcesses      func() ([]winapi.ProcessEntry, error)
	selfPID                func() uint32
	processElevated        func(pid uint32) (bool, error)
	attach                 func(pid uint32) error
	freeConsole            func()
	consoleWindow          func() windows.HWND
	terminalHostForConsole func(console windows.HWND) windows.HWND
	isTerminalHost         func(host windows.HWND, lookupName func(pid uint32) (string, bool)) bool
	consoleProcesses       func() []uint32
	processCreatedAt       func(pid uint32) (uint64, error)
}

func defaultDiscoveryDeps() discoveryDeps {
	return discoveryDeps{
		snapshotProcesses: winapi.SnapshotProcesses,
		selfPID: func() uint32 {
			return uint32(os.Getpid())
		},
		processElevated:        winapi.ProcessElevated,
		attach:                 winapi.Attach,
		freeConsole:            winapi.FreeConsole,
		consoleWindow:          winapi.ConsoleWindow,
		terminalHostForConsole: winapi.TerminalHostForConsole,
		isTerminalHost:         winapi.IsTerminalHost,
		consoleProcesses:       winapi.ConsoleProcesses,
		processCreatedAt: func(pid uint32) (uint64, error) {
			handle, err := winapi.OpenShellProcess(pid)
			if err != nil {
				return 0, err
			}
			created, err := winapi.CreatedAt(handle)
			_ = windows.CloseHandle(handle)
			return created, err
		},
	}
}

type managedConsole struct {
	session   ConsoleSession
	shellInfo procInfo
	clients   map[uint32]procInfo
}

type sessionDiscoverer struct {
	deps              discoveryDeps
	stateful          bool
	selfElevatedKnown bool
	selfElevated      bool
	elevatedCache     map[uint32]bool
	managedConsoles   map[uintptr]*managedConsole
	pendingClients    map[uintptr]map[uint32]procInfo
	probedNonTerminal map[uint32]procInfo
	lastSnapshot      map[uint32]procInfo
	lastParentLookups int
	lastAttachCalls   int
}

func newSessionDiscoverer(deps discoveryDeps) *sessionDiscoverer {
	return &sessionDiscoverer{
		deps:              deps,
		stateful:          true,
		elevatedCache:     make(map[uint32]bool),
		managedConsoles:   make(map[uintptr]*managedConsole),
		pendingClients:    make(map[uintptr]map[uint32]procInfo),
		probedNonTerminal: make(map[uint32]procInfo),
	}
}

func (d *sessionDiscoverer) markManaged(session ConsoleSession) {
	if !d.stateful {
		return
	}
	clients := make(map[uint32]procInfo)
	if pending, ok := d.pendingClients[session.Console]; ok {
		for pid, info := range pending {
			clients[pid] = info
		}
		delete(d.pendingClients, session.Console)
	}
	shellInfo, ok := clients[session.ShellPID]
	if !ok && d.lastSnapshot != nil {
		shellInfo, ok = d.lastSnapshot[session.ShellPID]
	}
	if ok {
		clients[session.ShellPID] = shellInfo
	}
	d.managedConsoles[session.Console] = &managedConsole{
		session:   session,
		shellInfo: shellInfo,
		clients:   clients,
	}
}

func (d *sessionDiscoverer) evictConsole(console uintptr) {
	if !d.stateful {
		return
	}
	delete(d.managedConsoles, console)
	delete(d.pendingClients, console)
}

func (d *sessionDiscoverer) evictExited(processes map[uint32]procInfo) {
	if !d.stateful {
		return
	}
	for pid := range d.elevatedCache {
		info, ok := processes[pid]
		if !ok || !strings.EqualFold(info.name, "WindowsTerminal.exe") {
			delete(d.elevatedCache, pid)
		}
	}
	for pid, cached := range d.probedNonTerminal {
		current, ok := processes[pid]
		if !ok || current != cached {
			delete(d.probedNonTerminal, pid)
		}
	}
	for console, managed := range d.managedConsoles {
		currentShell, ok := processes[managed.session.ShellPID]
		if !ok || (managed.shellInfo.name != "" && currentShell != managed.shellInfo) {
			delete(d.managedConsoles, console)
			continue
		}
		for pid, cached := range managed.clients {
			current, exists := processes[pid]
			if !exists || current != cached {
				delete(managed.clients, pid)
			}
		}
	}
}

func isKnownShell(lower string) bool {
	return lower == "nu.exe" || lower == "pwsh.exe" || lower == "powershell.exe" ||
		lower == "cmd.exe" || lower == "bash.exe" || lower == "wsl.exe"
}

func collectCandidates(processes map[uint32]procInfo, self uint32) ([]uint32, int) {
	memo := make(map[uint32]bool, len(processes))
	path := make([]uint32, 0, maxAncestorDepth)
	parentLookups := 0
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
		if isKnownShell(lower) {
			candidates = append(candidates, pid)
			continue
		}

		inTerminal := false
		resolved := false
		path = path[:0]
		ancestor := info.parent
		for range maxAncestorDepth {
			if cached, ok := memo[ancestor]; ok {
				inTerminal = cached
				resolved = true
				break
			}
			parentLookups++
			previous, ok := processes[ancestor]
			if !ok {
				resolved = true
				break
			}
			if strings.EqualFold(previous.name, "WindowsTerminal.exe") {
				memo[ancestor] = true
				inTerminal = true
				resolved = true
				break
			}
			path = append(path, ancestor)
			if previous.parent == ancestor || slices.Contains(path, previous.parent) {
				resolved = true
				break
			}
			ancestor = previous.parent
		}
		if resolved {
			for _, visited := range path {
				memo[visited] = inTerminal
			}
			memo[pid] = inTerminal
		}
		if inTerminal {
			candidates = append(candidates, pid)
		}
	}
	slices.Sort(candidates)
	return candidates, parentLookups
}

func isInManagedTree(pid uint32, processes map[uint32]procInfo, managedPIDs map[uint32]struct{}, memo map[uint32]bool) bool {
	if len(managedPIDs) == 0 {
		return false
	}
	if _, ok := managedPIDs[pid]; ok {
		return true
	}
	if cached, ok := memo[pid]; ok {
		return cached
	}
	path := make([]uint32, 0, maxAncestorDepth)
	cur := processes[pid].parent
	inManaged := false
	resolved := false
	for range maxAncestorDepth {
		if _, ok := managedPIDs[cur]; ok {
			inManaged = true
			resolved = true
			break
		}
		if cached, ok := memo[cur]; ok {
			inManaged = cached
			resolved = true
			break
		}
		previous, ok := processes[cur]
		if !ok || strings.EqualFold(previous.name, "WindowsTerminal.exe") {
			resolved = true
			break
		}
		path = append(path, cur)
		if previous.parent == cur || slices.Contains(path, previous.parent) {
			resolved = true
			break
		}
		cur = previous.parent
	}
	if resolved {
		for _, visited := range path {
			memo[visited] = inManaged
		}
		memo[pid] = inManaged
	}
	return inManaged
}

func (d *sessionDiscoverer) discoverReport() (DiscoveryReport, error) {
	entries, err := d.deps.snapshotProcesses()
	if err != nil {
		return DiscoveryReport{}, err
	}
	processes := make(map[uint32]procInfo, len(entries))
	for _, entry := range entries {
		processes[entry.PID] = procInfo{parent: entry.ParentPID, name: entry.Name}
	}
	d.lastSnapshot = processes
	d.evictExited(processes)
	if d.stateful {
		clear(d.pendingClients)
	}

	self := d.deps.selfPID()
	elevated := d.selfElevated
	if !d.stateful || !d.selfElevatedKnown {
		elevated, err = d.deps.processElevated(self)
		if err != nil {
			return DiscoveryReport{}, err
		}
		if d.stateful {
			d.selfElevated = elevated
			d.selfElevatedKnown = true
		}
	}

	var elevatedTerminalPIDs []uint32
	if !elevated {
		for pid, info := range processes {
			if !strings.EqualFold(info.name, "WindowsTerminal.exe") {
				continue
			}
			if d.stateful {
				if ok, cached := d.elevatedCache[pid]; cached {
					if ok {
						elevatedTerminalPIDs = append(elevatedTerminalPIDs, pid)
					}
					continue
				}
			}
			if ok, err := d.deps.processElevated(pid); err == nil {
				if d.stateful {
					d.elevatedCache[pid] = ok
				}
				if ok {
					elevatedTerminalPIDs = append(elevatedTerminalPIDs, pid)
				}
			}
		}
	}
	slices.Sort(elevatedTerminalPIDs)

	candidates, parentLookups := collectCandidates(processes, self)
	d.lastParentLookups = parentLookups
	d.lastAttachCalls = 0

	consoles := make(map[uintptr]struct{}, len(d.managedConsoles))
	var sessions []ConsoleSession
	var managedPIDs map[uint32]struct{}
	var managedTreeMemo map[uint32]bool
	if d.stateful && len(d.managedConsoles) > 0 {
		managedPIDs = make(map[uint32]struct{}, len(d.managedConsoles)*2)
		managedTreeMemo = make(map[uint32]bool)
		for console, managed := range d.managedConsoles {
			consoles[console] = struct{}{}
			sessions = append(sessions, managed.session)
			managedPIDs[managed.session.ShellPID] = struct{}{}
			for pid := range managed.clients {
				managedPIDs[pid] = struct{}{}
			}
		}
	}

	lookupName := func(pid uint32) (string, bool) {
		info, ok := processes[pid]
		if !ok || info.name == "" {
			return "", false
		}
		return info.name, true
	}

	visitedPIDs := make(map[uint32]struct{})
	terminalHosts := make(map[windows.HWND]bool)
	attached := false

	for _, pid := range candidates {
		if _, visited := visitedPIDs[pid]; visited {
			continue
		}
		if d.stateful {
			if _, nonTerm := d.probedNonTerminal[pid]; nonTerm {
				continue
			}
			if isInManagedTree(pid, processes, managedPIDs, managedTreeMemo) {
				continue
			}
		}
		d.lastAttachCalls++
		if err := d.deps.attach(pid); err != nil {
			continue
		}
		attached = true
		visitedPIDs[pid] = struct{}{}

		consoleHWND := d.deps.consoleWindow()
		console := uintptr(consoleHWND)
		if _, seen := consoles[console]; seen {
			continue
		}
		consoles[console] = struct{}{}

		host := d.deps.terminalHostForConsole(consoleHWND)
		isTerm, ok := terminalHosts[host]
		if !ok {
			isTerm = d.deps.isTerminalHost(host, lookupName)
			terminalHosts[host] = isTerm
		}
		if !isTerm {
			if console != 0 {
				for _, clientPID := range d.deps.consoleProcesses() {
					visitedPIDs[clientPID] = struct{}{}
					if d.stateful && clientPID != self {
						if info, exists := processes[clientPID]; exists {
							d.probedNonTerminal[clientPID] = info
						}
					}
				}
			}
			if d.stateful {
				if info, exists := processes[pid]; exists {
					d.probedNonTerminal[pid] = info
				}
			}
			continue
		}

		var clients []timedClient
		var consoleClients map[uint32]procInfo
		if d.stateful {
			consoleClients = make(map[uint32]procInfo)
			if info, exists := processes[pid]; exists {
				consoleClients[pid] = info
			}
		}
		for _, clientPID := range d.deps.consoleProcesses() {
			visitedPIDs[clientPID] = struct{}{}
			if clientPID == self {
				continue
			}
			info, exists := processes[clientPID]
			if !exists {
				continue
			}
			if d.stateful {
				consoleClients[clientPID] = info
			}
			created, err := d.deps.processCreatedAt(clientPID)
			if err != nil {
				continue
			}
			clients = append(clients, timedClient{created: created, pid: clientPID})
		}
		if root, ok := earliestClient(clients, self); ok {
			if d.stateful {
				d.pendingClients[console] = consoleClients
			}
			sessions = append(sessions, ConsoleSession{
				ShellPID: root.pid,
				Created:  root.created,
				Shell:    processes[root.pid].name,
				Console:  console,
				Terminal: uintptr(host),
			})
		}
	}
	if attached {
		d.deps.freeConsole()
	}
	slices.SortFunc(sessions, func(a, b ConsoleSession) int {
		return cmp.Compare(a.ShellPID, b.ShellPID)
	})
	return DiscoveryReport{
		Sessions:             normalizeSession(sessions),
		ElevatedTerminalPIDs: normalizeUint32(elevatedTerminalPIDs),
	}, nil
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
	discoverer := &sessionDiscoverer{deps: defaultDiscoveryDeps()}
	return discoverer.discoverReport()
}

func readyEventName(identity string, console uintptr, created uint64) string {
	return fmt.Sprintf(`%sCuesor-auto-%s-%d-%d-ready`, winapi.KernelObjectNamespacePrefix(), identity, console, created)
}

func readyName(session ConsoleSession) (string, error) {
	identity, err := winapi.Identity()
	if err != nil {
		return "", err
	}
	return readyEventName(identity, session.Console, session.Created), nil
}

func openVerifiedEvent(name string) (windows.Handle, error) {
	handle, err := windows.OpenEvent(windows.SYNCHRONIZE|windows.READ_CONTROL, false, winapi.UTF16Ptr(name))
	if err != nil {
		return 0, err
	}
	if err := winapi.VerifyKernelObjectSecurity(handle); err != nil {
		_ = windows.CloseHandle(handle)
		return 0, err
	}
	return handle, nil
}

func isReady(session ConsoleSession) bool {
	name, err := readyName(session)
	if err != nil {
		return false
	}
	handle, err := openVerifiedEvent(name)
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

func readAllHandle(handle windows.Handle) ([]byte, error) {
	var out []byte
	buf := make([]byte, 4096)
	for {
		var n uint32
		err := windows.ReadFile(handle, buf, &n, nil)
		if n > 0 {
			out = append(out, buf[:n]...)
		}
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return out, nil
		}
	}
}

// takeWorkerError consumes the single failure report a worker may write
// without following NTFS junctions or symlinks.
func takeWorkerError(directory string, controllerPID uint32) string {
	if err := settings.ValidateDirectory(directory); err != nil {
		return ""
	}
	path := filepath.Join(directory, "last-worker-error.json")
	handle, err := settings.OpenSafeRegularFile(
		path,
		windows.GENERIC_READ|windows.DELETE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
	)
	if err != nil {
		return ""
	}
	bytes, readErr := readAllHandle(handle)
	_ = settings.MarkHandleForDelete(handle)
	_ = windows.CloseHandle(handle)
	if readErr != nil {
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
