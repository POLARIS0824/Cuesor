//go:build windows

package engine

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/POLARIS0824/Cuesor/internal/winapi"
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

func TestRuntimeStatusEqual(t *testing.T) {
	base := RuntimeStatus{
		ControllerPID: 100,
		Sessions: []ConsoleSession{
			{ShellPID: 200, Created: 300, Shell: "pwsh.exe", Console: 10, Terminal: 20},
		},
		WorkerPIDs:           []uint32{400},
		Errors:               []string{"err1"},
		ElevatedTerminalPIDs: []uint32{500},
	}
	if !runtimeStatusEqual(base, cloneRuntimeStatus(base)) {
		t.Fatal("identical RuntimeStatus reported unequal")
	}

	diffPID := cloneRuntimeStatus(base)
	diffPID.ControllerPID = 101
	if runtimeStatusEqual(base, diffPID) {
		t.Error("ControllerPID difference not detected")
	}

	diffSession := cloneRuntimeStatus(base)
	diffSession.Sessions[0].Shell = "nu.exe"
	if runtimeStatusEqual(base, diffSession) {
		t.Error("Sessions difference not detected")
	}

	diffWorkers := cloneRuntimeStatus(base)
	diffWorkers.WorkerPIDs = []uint32{401}
	if runtimeStatusEqual(base, diffWorkers) {
		t.Error("WorkerPIDs difference not detected")
	}

	diffErrors := cloneRuntimeStatus(base)
	diffErrors.Errors = []string{}
	if runtimeStatusEqual(base, diffErrors) {
		t.Error("Errors difference not detected")
	}

	diffElevated := cloneRuntimeStatus(base)
	diffElevated.ElevatedTerminalPIDs = []uint32{500, 501}
	if runtimeStatusEqual(base, diffElevated) {
		t.Error("ElevatedTerminalPIDs difference not detected")
	}
}

func TestStatusPublisherStartupAndIdleDeduplication(t *testing.T) {
	var writes, callbacks int
	pub := statusPublisher{
		write: func(RuntimeStatus) error {
			writes++
			return nil
		},
		onStatus: func(RuntimeStatus) {
			callbacks++
		},
	}

	empty := RuntimeStatus{
		ControllerPID:        42,
		Sessions:             []ConsoleSession{},
		WorkerPIDs:           []uint32{},
		Errors:               []string{},
		ElevatedTerminalPIDs: []uint32{},
	}

	// Startup tick must always write and notify even when slices are empty.
	pub.publish(empty)
	if writes != 1 || callbacks != 1 {
		t.Fatalf("startup tick: writes=%d callbacks=%d, want 1, 1", writes, callbacks)
	}

	// Identical idle ticks produce zero writes and zero callbacks.
	for range 5 {
		pub.publish(empty)
	}
	if writes != 1 || callbacks != 1 {
		t.Fatalf("idle ticks: writes=%d callbacks=%d, want 1, 1", writes, callbacks)
	}

	// Any field change re-publishes immediately.
	withSession := cloneRuntimeStatus(empty)
	withSession.Sessions = []ConsoleSession{{ShellPID: 10, Created: 1, Shell: "pwsh.exe", Console: 100, Terminal: 200}}
	withSession.WorkerPIDs = []uint32{99}
	pub.publish(withSession)
	if writes != 2 || callbacks != 2 {
		t.Fatalf("session change: writes=%d callbacks=%d, want 2, 2", writes, callbacks)
	}

	// Mutating caller's slice after publish must not alias stored status.
	withSession.WorkerPIDs[0] = 777
	pub.publish(withSession)
	if writes != 3 || callbacks != 3 {
		t.Fatalf("post-mutation change: writes=%d callbacks=%d, want 3, 3", writes, callbacks)
	}

	// Transient worker error appears and clears on the next tick.
	withErr := cloneRuntimeStatus(withSession)
	withErr.Errors = []string{"worker failed"}
	pub.publish(withErr)
	if writes != 4 || callbacks != 4 {
		t.Fatalf("error transition: writes=%d callbacks=%d, want 4, 4", writes, callbacks)
	}
	pub.publish(withSession)
	if writes != 5 || callbacks != 5 {
		t.Fatalf("error cleared transition: writes=%d callbacks=%d, want 5, 5", writes, callbacks)
	}
}

func TestStatusPublisherRetriesWriteWithoutReNotifyingUI(t *testing.T) {
	var writeAttempts, callbacks int
	failWrites := true
	pub := statusPublisher{
		write: func(RuntimeStatus) error {
			writeAttempts++
			if failWrites {
				return errors.New("file locked")
			}
			return nil
		},
		onStatus: func(RuntimeStatus) {
			callbacks++
		},
	}

	status := RuntimeStatus{
		ControllerPID:        10,
		Sessions:             []ConsoleSession{},
		WorkerPIDs:           []uint32{},
		Errors:               []string{},
		ElevatedTerminalPIDs: []uint32{},
	}

	// Tick 1: write fails, UI still notified once.
	pub.publish(status)
	if writeAttempts != 1 || callbacks != 1 {
		t.Fatalf("tick 1: writes=%d callbacks=%d, want 1, 1", writeAttempts, callbacks)
	}

	// Tick 2: write retries on identical status, UI is not woken again.
	failWrites = false
	pub.publish(status)
	if writeAttempts != 2 || callbacks != 1 {
		t.Fatalf("tick 2: writes=%d callbacks=%d, want 2, 1", writeAttempts, callbacks)
	}

	// Tick 3: steady state after retry succeeded.
	pub.publish(status)
	if writeAttempts != 2 || callbacks != 1 {
		t.Fatalf("tick 3: writes=%d callbacks=%d, want 2, 1", writeAttempts, callbacks)
	}
}

func BenchmarkStatusPublisherIdleTicks(b *testing.B) {
	status := RuntimeStatus{
		ControllerPID: 100,
		Sessions: []ConsoleSession{
			{ShellPID: 200, Created: 300, Shell: "pwsh.exe", Console: 10, Terminal: 20},
			{ShellPID: 201, Created: 301, Shell: "nu.exe", Console: 11, Terminal: 20},
		},
		WorkerPIDs:           []uint32{400, 401},
		Errors:               []string{},
		ElevatedTerminalPIDs: []uint32{},
	}

	b.Run("baseline_unconditional", func(b *testing.B) {
		var writes, callbacks int
		write := func(RuntimeStatus) error {
			writes++
			return nil
		}
		onStatus := func(RuntimeStatus) {
			callbacks++
		}
		b.ResetTimer()
		for range b.N {
			_ = write(status)
			onStatus(status)
		}
		b.ReportMetric(float64(writes)/float64(b.N), "writes/op")
		b.ReportMetric(float64(callbacks)/float64(b.N), "callbacks/op")
	})

	b.Run("deduplicated", func(b *testing.B) {
		var writes, callbacks int
		pub := statusPublisher{
			write: func(RuntimeStatus) error {
				writes++
				return nil
			},
			onStatus: func(RuntimeStatus) {
				callbacks++
			},
		}
		pub.publish(status)
		writes, callbacks = 0, 0
		b.ResetTimer()
		for range b.N {
			pub.publish(status)
		}
		b.ReportMetric(float64(writes)/float64(b.N), "writes/op")
		b.ReportMetric(float64(callbacks)/float64(b.N), "callbacks/op")
	})
}

func TestCollectCandidatesMemoizesAncestryAndSkipsKnownShellWalk(t *testing.T) {
	processes := map[uint32]procInfo{
		1:  {parent: 0, name: "System"},
		10: {parent: 1, name: "explorer.exe"},
		20: {parent: 10, name: "WindowsTerminal.exe"},
		// Known shell under explorer (standalone): must be added with 0 parent lookups.
		30: {parent: 10, name: "cmd.exe"},
		// Cycle in unrelated processes must terminate safely.
		900: {parent: 901, name: "cycleA.exe"},
		901: {parent: 900, name: "cycleB.exe"},
	}

	// Build a 15-level chain under WindowsTerminal.exe with 40 leaf children.
	prev := uint32(20)
	for i := uint32(100); i < 115; i++ {
		processes[i] = procInfo{parent: prev, name: "tool.exe"}
		prev = i
	}
	for i := uint32(200); i < 240; i++ {
		processes[i] = procInfo{parent: prev, name: "worker-child.exe"}
	}

	// Build a 15-level unrelated chain with 40 leaf children.
	prev = 10
	for i := uint32(300); i < 315; i++ {
		processes[i] = procInfo{parent: prev, name: "bg.exe"}
		prev = i
	}
	for i := uint32(400); i < 440; i++ {
		processes[i] = procInfo{parent: prev, name: "bg-child.exe"}
	}

	candidates, lookups := collectCandidates(processes, 9999)

	// Expected candidates: cmd.exe (30) + 15 chain nodes (100..114) + 40 leaves (200..239) = 56.
	if len(candidates) != 56 {
		t.Fatalf("len(candidates) = %d, want 56", len(candidates))
	}
	if !slices.Contains(candidates, 30) || !slices.Contains(candidates, 100) || !slices.Contains(candidates, 239) {
		t.Fatalf("missing expected candidates: %v", candidates)
	}
	if slices.Contains(candidates, 300) || slices.Contains(candidates, 400) || slices.Contains(candidates, 900) {
		t.Fatalf("unexpected non-terminal candidate included: %v", candidates)
	}

	// Regression guard: without memoization, 40+15 WT descendants and 40+15 unrelated
	// processes would require >1000 parent lookups. With memoization each PID is
	// visited at most once, so lookups <= len(processes).
	if lookups > len(processes) {
		t.Fatalf("parentLookups = %d, want <= %d (memoization regressed)", lookups, len(processes))
	}

	// Verify known shells skip parent walking completely.
	knownOnly := map[uint32]procInfo{
		1:  {parent: 0, name: "WindowsTerminal.exe"},
		10: {parent: 1, name: "pwsh.exe"},
		11: {parent: 10, name: "cmd.exe"},
	}
	got, knownLookups := collectCandidates(knownOnly, 9999)
	if !slices.Equal(got, []uint32{10, 11}) {
		t.Fatalf("knownOnly candidates = %v, want [10 11]", got)
	}
	if knownLookups != 0 {
		t.Fatalf("knownOnly parentLookups = %d, want 0", knownLookups)
	}
}

type fakeDiscoveryEnv struct {
	self          uint32
	selfElevated  bool
	entries       []winapi.ProcessEntry
	elevatedPIDs  map[uint32]bool
	attachedPID   uint32
	pidConsole    map[uint32]windows.HWND
	consoleHost   map[windows.HWND]windows.HWND
	hostIsTerm    map[windows.HWND]bool
	hostPID       map[windows.HWND]uint32
	consoleClient map[windows.HWND][]uint32
	createdAt     map[uint32]uint64

	attachCalls      int
	freeConsoleCalls int
	hostResolveCalls int
	isTerminalCalls  int
	elevatedCalls    map[uint32]int
	createdAtCalls   map[uint32]int
	snapshotNameHits int
}

func newFakeDiscoveryEnv(self uint32) *fakeDiscoveryEnv {
	return &fakeDiscoveryEnv{
		self:           self,
		elevatedPIDs:   make(map[uint32]bool),
		pidConsole:     make(map[uint32]windows.HWND),
		consoleHost:    make(map[windows.HWND]windows.HWND),
		hostIsTerm:     make(map[windows.HWND]bool),
		hostPID:        make(map[windows.HWND]uint32),
		consoleClient:  make(map[windows.HWND][]uint32),
		createdAt:      make(map[uint32]uint64),
		elevatedCalls:  make(map[uint32]int),
		createdAtCalls: make(map[uint32]int),
	}
}

func (f *fakeDiscoveryEnv) deps() discoveryDeps {
	return discoveryDeps{
		snapshotProcesses: func() ([]winapi.ProcessEntry, error) {
			return slices.Clone(f.entries), nil
		},
		selfPID: func() uint32 {
			return f.self
		},
		processElevated: func(pid uint32) (bool, error) {
			f.elevatedCalls[pid]++
			if pid == f.self {
				return f.selfElevated, nil
			}
			return f.elevatedPIDs[pid], nil
		},
		attach: func(pid uint32) error {
			f.attachCalls++
			if _, ok := f.pidConsole[pid]; !ok {
				return errors.New("no console")
			}
			f.attachedPID = pid
			return nil
		},
		freeConsole: func() {
			f.freeConsoleCalls++
			f.attachedPID = 0
		},
		consoleWindow: func() windows.HWND {
			return f.pidConsole[f.attachedPID]
		},
		terminalHostForConsole: func(console windows.HWND) windows.HWND {
			f.hostResolveCalls++
			return f.consoleHost[console]
		},
		isTerminalHost: func(host windows.HWND, lookupName func(pid uint32) (string, bool)) bool {
			f.isTerminalCalls++
			if lookupName != nil {
				if pid := f.hostPID[host]; pid != 0 {
					if name, ok := lookupName(pid); ok {
						f.snapshotNameHits++
						return f.hostIsTerm[host] && name == "WindowsTerminal.exe"
					}
				}
			}
			return f.hostIsTerm[host]
		},
		consoleProcesses: func() []uint32 {
			console := f.pidConsole[f.attachedPID]
			return slices.Clone(f.consoleClient[console])
		},
		processCreatedAt: func(pid uint32) (uint64, error) {
			f.createdAtCalls[pid]++
			created, ok := f.createdAt[pid]
			if !ok {
				return 0, errors.New("missing process")
			}
			return created, nil
		},
	}
}

func TestDiscoverDeduplicatesSiblingsSkipsSelfAndCachesHost(t *testing.T) {
	env := newFakeDiscoveryEnv(999)
	env.entries = []winapi.ProcessEntry{
		{PID: 999, ParentPID: 1, Name: "Cuesor.exe"},
		{PID: 50, ParentPID: 1, Name: "WindowsTerminal.exe"},
		// Console 1000: shell 100 + two sibling descendants 101, 102
		{PID: 100, ParentPID: 50, Name: "pwsh.exe"},
		{PID: 101, ParentPID: 100, Name: "git.exe"},
		{PID: 102, ParentPID: 101, Name: "ssh.exe"},
		// Console 1001: second tab in the SAME WindowsTerminal host 5000
		{PID: 200, ParentPID: 50, Name: "nu.exe"},
		{PID: 201, ParentPID: 200, Name: "cargo.exe"},
	}
	env.pidConsole[100] = 1000
	env.pidConsole[101] = 1000
	env.pidConsole[102] = 1000
	env.pidConsole[200] = 1001
	env.pidConsole[201] = 1001
	env.consoleHost[1000] = 5000
	env.consoleHost[1001] = 5000
	env.hostIsTerm[5000] = true
	env.hostPID[5000] = 50
	env.consoleClient[1000] = []uint32{999, 100, 101, 102}
	env.consoleClient[1001] = []uint32{999, 200, 201}
	env.createdAt[100] = 10
	env.createdAt[101] = 20
	env.createdAt[102] = 30
	env.createdAt[200] = 15
	env.createdAt[201] = 25

	discoverer := &sessionDiscoverer{deps: env.deps()}
	report, err := discoverer.discoverReport()
	if err != nil {
		t.Fatalf("discoverReport error: %v", err)
	}
	if len(report.Sessions) != 2 {
		t.Fatalf("len(Sessions) = %d, want 2: %+v", len(report.Sessions), report.Sessions)
	}
	if report.Sessions[0].ShellPID != 100 || report.Sessions[1].ShellPID != 200 {
		t.Fatalf("unexpected sessions: %+v", report.Sessions)
	}
	// Sibling deduplication: 2 consoles across 5 candidates must trigger only 2 attaches.
	if env.attachCalls != 2 {
		t.Fatalf("attachCalls = %d, want 2", env.attachCalls)
	}
	// Self PID must never be opened via OpenShellProcess / processCreatedAt.
	if env.createdAtCalls[999] != 0 {
		t.Fatalf("self PID opened %d times, want 0", env.createdAtCalls[999])
	}
	// Both consoles share host HWND 5000, so isTerminalHost must run once and use snapshot lookup.
	if env.isTerminalCalls != 1 {
		t.Fatalf("isTerminalCalls = %d, want 1", env.isTerminalCalls)
	}
	if env.snapshotNameHits != 1 {
		t.Fatalf("snapshotNameHits = %d, want 1", env.snapshotNameHits)
	}
	if env.freeConsoleCalls != 1 {
		t.Fatalf("freeConsoleCalls = %d, want 1", env.freeConsoleCalls)
	}
}

func TestStatefulDiscovererSteadyStateZeroAttachAndEviction(t *testing.T) {
	env := newFakeDiscoveryEnv(999)
	env.entries = []winapi.ProcessEntry{
		{PID: 999, ParentPID: 1, Name: "Cuesor.exe"},
		{PID: 50, ParentPID: 1, Name: "WindowsTerminal.exe"},
		{PID: 51, ParentPID: 1, Name: "WindowsTerminal.exe"},
		{PID: 100, ParentPID: 50, Name: "pwsh.exe"},
		{PID: 101, ParentPID: 100, Name: "go.exe"},
		// Standalone non-terminal cmd.exe
		{PID: 300, ParentPID: 1, Name: "cmd.exe"},
	}
	env.elevatedPIDs[51] = true
	env.pidConsole[100] = 1000
	env.pidConsole[101] = 1000
	env.pidConsole[300] = 3000
	env.consoleHost[1000] = 5000
	env.consoleHost[3000] = 6000
	env.hostIsTerm[5000] = true
	env.hostIsTerm[6000] = false
	env.hostPID[5000] = 50
	env.consoleClient[1000] = []uint32{999, 100, 101}
	env.consoleClient[3000] = []uint32{999, 300}
	env.createdAt[100] = 100
	env.createdAt[101] = 110

	discoverer := newSessionDiscoverer(env.deps())

	// Tick 1: initial discovery.
	report1, err := discoverer.discoverReport()
	if err != nil {
		t.Fatalf("tick 1 error: %v", err)
	}
	if len(report1.Sessions) != 1 || report1.Sessions[0].ShellPID != 100 {
		t.Fatalf("tick 1 sessions = %+v", report1.Sessions)
	}
	if !slices.Equal(report1.ElevatedTerminalPIDs, []uint32{51}) {
		t.Fatalf("tick 1 elevated = %v, want [51]", report1.ElevatedTerminalPIDs)
	}
	if env.attachCalls != 2 {
		t.Fatalf("tick 1 attachCalls = %d, want 2 (pwsh + standalone cmd)", env.attachCalls)
	}
	discoverer.markManaged(report1.Sessions[0])

	// Tick 2: steady state + new child process 102 spawned under managed shell 100.
	env.attachCalls = 0
	env.freeConsoleCalls = 0
	env.elevatedCalls = make(map[uint32]int)
	env.entries = append(env.entries, winapi.ProcessEntry{PID: 102, ParentPID: 100, Name: "rustc.exe"})
	env.pidConsole[102] = 1000
	env.consoleClient[1000] = append(env.consoleClient[1000], 102)
	env.createdAt[102] = 120

	report2, err := discoverer.discoverReport()
	if err != nil {
		t.Fatalf("tick 2 error: %v", err)
	}
	if !slices.Equal(report2.Sessions, report1.Sessions) {
		t.Fatalf("tick 2 sessions = %+v, want %+v", report2.Sessions, report1.Sessions)
	}
	if !slices.Equal(report2.ElevatedTerminalPIDs, []uint32{51}) {
		t.Fatalf("tick 2 elevated = %v, want [51]", report2.ElevatedTerminalPIDs)
	}
	if env.attachCalls != 0 {
		t.Fatalf("steady-state tick attachCalls = %d, want 0", env.attachCalls)
	}
	if env.freeConsoleCalls != 0 {
		t.Fatalf("steady-state tick freeConsoleCalls = %d, want 0", env.freeConsoleCalls)
	}
	if len(env.elevatedCalls) != 0 {
		t.Fatalf("steady-state tick processElevated calls = %v, want empty", env.elevatedCalls)
	}

	// Tick 3: new shell tab opens (PID 200) -> only new shell is probed.
	env.entries = append(env.entries, winapi.ProcessEntry{PID: 200, ParentPID: 50, Name: "nu.exe"})
	env.pidConsole[200] = 2000
	env.consoleHost[2000] = 5000
	env.consoleClient[2000] = []uint32{999, 200}
	env.createdAt[200] = 200

	report3, err := discoverer.discoverReport()
	if err != nil {
		t.Fatalf("tick 3 error: %v", err)
	}
	if len(report3.Sessions) != 2 || report3.Sessions[1].ShellPID != 200 {
		t.Fatalf("tick 3 sessions = %+v", report3.Sessions)
	}
	if env.attachCalls != 1 {
		t.Fatalf("tick 3 attachCalls = %d, want 1", env.attachCalls)
	}
	discoverer.markManaged(report3.Sessions[1])

	// Tick 4: worker exits for console 1000 and standalone PID 300 is reused by a new WT shell.
	discoverer.evictConsole(1000)
	env.attachCalls = 0
	for i := range env.entries {
		if env.entries[i].PID == 300 {
			env.entries[i] = winapi.ProcessEntry{PID: 300, ParentPID: 50, Name: "pwsh.exe"}
		}
	}
	env.pidConsole[300] = 3001
	env.consoleHost[3001] = 5000
	env.consoleClient[3001] = []uint32{999, 300}
	env.createdAt[300] = 300

	report4, err := discoverer.discoverReport()
	if err != nil {
		t.Fatalf("tick 4 error: %v", err)
	}
	// Expect console 1000 (re-discovered after evictConsole), 2000 (still managed), and 3001 (PID 300 reused).
	if len(report4.Sessions) != 3 {
		t.Fatalf("tick 4 sessions = %+v, want 3 sessions", report4.Sessions)
	}
	if env.attachCalls != 2 {
		t.Fatalf("tick 4 attachCalls = %d, want 2 (evicted 1000 + reused 300)", env.attachCalls)
	}
}

func buildSyntheticDiscoveryEnv(unrelatedCount, tabCount, childrenPerTab int) *fakeDiscoveryEnv {
	env := newFakeDiscoveryEnv(1)
	env.entries = append(env.entries,
		winapi.ProcessEntry{PID: 1, ParentPID: 0, Name: "Cuesor.exe"},
		winapi.ProcessEntry{PID: 2, ParentPID: 0, Name: "explorer.exe"},
		winapi.ProcessEntry{PID: 10, ParentPID: 2, Name: "WindowsTerminal.exe"},
	)
	env.hostIsTerm[9000] = true
	env.hostPID[9000] = 10

	nextPID := uint32(100)
	for i := range unrelatedCount {
		parent := uint32(2)
		if i%8 != 0 {
			parent = nextPID - 1
		}
		env.entries = append(env.entries, winapi.ProcessEntry{
			PID:       nextPID,
			ParentPID: parent,
			Name:      "service.exe",
		})
		nextPID++
	}

	for tab := range tabCount {
		shellPID := nextPID
		nextPID++
		console := windows.HWND(10000 + tab)
		env.entries = append(env.entries, winapi.ProcessEntry{
			PID:       shellPID,
			ParentPID: 10,
			Name:      "pwsh.exe",
		})
		env.pidConsole[shellPID] = console
		env.consoleHost[console] = 9000
		env.createdAt[shellPID] = uint64(1000 + tab)
		clients := []uint32{1, shellPID}

		parent := shellPID
		for c := range childrenPerTab {
			childPID := nextPID
			nextPID++
			env.entries = append(env.entries, winapi.ProcessEntry{
				PID:       childPID,
				ParentPID: parent,
				Name:      "buildtool.exe",
			})
			env.pidConsole[childPID] = console
			env.createdAt[childPID] = uint64(2000 + tab*100 + c)
			clients = append(clients, childPID)
			if c%3 == 0 {
				parent = childPID
			}
		}
		env.consoleClient[console] = clients
	}
	return env
}

func BenchmarkDiscoverReportSyntheticTree(b *testing.B) {
	env := buildSyntheticDiscoveryEnv(300, 4, 10)
	deps := env.deps()
	var totalLookups, totalAttaches int
	b.ResetTimer()
	for range b.N {
		d := &sessionDiscoverer{deps: deps}
		if _, err := d.discoverReport(); err != nil {
			b.Fatal(err)
		}
		totalLookups += d.lastParentLookups
		totalAttaches += d.lastAttachCalls
	}
	b.ReportMetric(float64(totalLookups)/float64(b.N), "lookups/op")
	b.ReportMetric(float64(totalAttaches)/float64(b.N), "attaches/op")
}

func BenchmarkStatefulDiscovererSteadyState(b *testing.B) {
	env := buildSyntheticDiscoveryEnv(300, 4, 10)
	d := newSessionDiscoverer(env.deps())
	report, err := d.discoverReport()
	if err != nil {
		b.Fatal(err)
	}
	for _, s := range report.Sessions {
		d.markManaged(s)
	}
	var totalLookups, totalAttaches int
	b.ResetTimer()
	for range b.N {
		if _, err := d.discoverReport(); err != nil {
			b.Fatal(err)
		}
		totalLookups += d.lastParentLookups
		totalAttaches += d.lastAttachCalls
	}
	b.ReportMetric(float64(totalLookups)/float64(b.N), "lookups/op")
	b.ReportMetric(float64(totalAttaches)/float64(b.N), "attaches/op")
}

func TestWaitForWorkersAndClose(t *testing.T) {
	t.Run("empty_and_invalid_handles", func(t *testing.T) {
		var waits, closes int
		waitForWorkersAndClose(
			nil,
			workerShutdownTimeout,
			time.Now,
			func([]windows.Handle, bool, uint32) (uint32, error) {
				waits++
				return 0, nil
			},
			func(windows.Handle) error {
				closes++
				return nil
			},
		)
		waitForWorkersAndClose(
			[]*workerProcess{nil, {process: 0}, {process: windows.InvalidHandle}},
			workerShutdownTimeout,
			time.Now,
			func([]windows.Handle, bool, uint32) (uint32, error) {
				waits++
				return 0, nil
			},
			func(windows.Handle) error {
				closes++
				return nil
			},
		)
		if waits != 0 || closes != 0 {
			t.Fatalf("waits=%d closes=%d, want 0, 0", waits, closes)
		}
	})

	t.Run("chunks_above_64_and_clamps_submillisecond", func(t *testing.T) {
		workers := make([]*workerProcess, 130)
		for i := range workers {
			workers[i] = &workerProcess{process: windows.Handle(i + 1)}
		}
		workers = append(workers, &workerProcess{process: 0}, &workerProcess{process: windows.InvalidHandle})

		curTime := time.Unix(1000, 0)
		var batchSizes []int
		var timeouts []uint32
		var closed []windows.Handle

		waitForWorkersAndClose(
			workers,
			1500*time.Millisecond,
			func() time.Time { return curTime },
			func(handles []windows.Handle, waitAll bool, timeoutMs uint32) (uint32, error) {
				if !waitAll {
					t.Error("expected waitAll=true")
				}
				batchSizes = append(batchSizes, len(handles))
				timeouts = append(timeouts, timeoutMs)
				switch len(batchSizes) {
				case 1:
					curTime = curTime.Add(500 * time.Millisecond)
				case 2:
					// Leave 500 microseconds remaining for batch 3 -> must clamp to 1ms.
					curTime = curTime.Add(999*time.Millisecond + 500*time.Microsecond)
				}
				return windows.WAIT_OBJECT_0, nil
			},
			func(h windows.Handle) error {
				closed = append(closed, h)
				return nil
			},
		)

		if !slices.Equal(batchSizes, []int{64, 64, 2}) {
			t.Fatalf("batchSizes = %v, want [64 64 2]", batchSizes)
		}
		if !slices.Equal(timeouts, []uint32{1500, 1000, 1}) {
			t.Fatalf("timeouts = %v, want [1500 1000 1]", timeouts)
		}
		if len(closed) != 130 {
			t.Fatalf("closed = %d handles, want 130", len(closed))
		}
	})

	t.Run("stops_remaining_batches_on_timeout_and_closes_all_handles", func(t *testing.T) {
		workers := make([]*workerProcess, 70)
		for i := range workers {
			workers[i] = &workerProcess{process: windows.Handle(i + 1)}
		}
		var batchCalls int
		var closed int
		waitForWorkersAndClose(
			workers,
			1500*time.Millisecond,
			time.Now,
			func(handles []windows.Handle, waitAll bool, timeoutMs uint32) (uint32, error) {
				batchCalls++
				return winapi.WaitTimeout, nil
			},
			func(windows.Handle) error {
				closed++
				return nil
			},
		)
		if batchCalls != 1 {
			t.Fatalf("batchCalls = %d, want 1 after WaitTimeout", batchCalls)
		}
		if closed != 70 {
			t.Fatalf("closed = %d, want 70", closed)
		}
	})

	t.Run("closes_all_handles_on_wait_error", func(t *testing.T) {
		workers := []*workerProcess{{process: 1}, {process: 2}, {process: 3}}
		var closed int
		waitForWorkersAndClose(
			workers,
			1500*time.Millisecond,
			time.Now,
			func([]windows.Handle, bool, uint32) (uint32, error) {
				return windows.WAIT_FAILED, errors.New("wait failed")
			},
			func(windows.Handle) error {
				closed++
				return nil
			},
		)
		if closed != 3 {
			t.Fatalf("closed = %d, want 3", closed)
		}
	})
}

func TestWaitForWorkersAndCloseTimingRegression(t *testing.T) {
	// 4 unsignaled real Windows events sharing a 150ms deadline must finish near
	// 150ms rather than sequentially scaling to 4 * 150ms = 600ms.
	const n = 4
	const timeout = 150 * time.Millisecond
	workers := make([]*workerProcess, n)
	for i := range n {
		ev, err := windows.CreateEvent(nil, 1, 0, nil)
		if err != nil {
			t.Fatalf("CreateEvent: %v", err)
		}
		workers[i] = &workerProcess{process: ev}
	}

	var closed int
	start := time.Now()
	waitForWorkersAndClose(
		workers,
		timeout,
		time.Now,
		windows.WaitForMultipleObjects,
		func(h windows.Handle) error {
			closed++
			return windows.CloseHandle(h)
		},
	)
	elapsed := time.Since(start)
	if closed != n {
		t.Fatalf("closed = %d, want %d", closed, n)
	}
	if elapsed >= 450*time.Millisecond {
		t.Fatalf("shared-deadline wait took %v for %d workers (timeout %v); looks sequential", elapsed, n, timeout)
	}

	// Parallel completion: 8 workers signaled after 40ms with 1500ms timeout.
	const parallelCount = 8
	parallelWorkers := make([]*workerProcess, parallelCount)
	events := make([]windows.Handle, parallelCount)
	for i := range parallelCount {
		ev, err := windows.CreateEvent(nil, 1, 0, nil)
		if err != nil {
			t.Fatalf("CreateEvent: %v", err)
		}
		events[i] = ev
		parallelWorkers[i] = &workerProcess{process: ev}
	}
	go func() {
		time.Sleep(40 * time.Millisecond)
		for _, ev := range events {
			_ = windows.SetEvent(ev)
		}
	}()

	closed = 0
	start = time.Now()
	waitForWorkersAndClose(
		parallelWorkers,
		workerShutdownTimeout,
		time.Now,
		windows.WaitForMultipleObjects,
		func(h windows.Handle) error {
			closed++
			return windows.CloseHandle(h)
		},
	)
	elapsed = time.Since(start)
	if closed != parallelCount {
		t.Fatalf("parallel closed = %d, want %d", closed, parallelCount)
	}
	if elapsed >= 750*time.Millisecond {
		t.Fatalf("parallel signaled wait took %v, want < 750ms", elapsed)
	}
}

func TestStopNonceGenerationAndValidation(t *testing.T) {
	first, err := GenerateStopNonce()
	if err != nil {
		t.Fatalf("GenerateStopNonce: %v", err)
	}
	second, err := GenerateStopNonce()
	if err != nil {
		t.Fatalf("GenerateStopNonce (second): %v", err)
	}
	if !ValidStopNonce(first) || !ValidStopNonce(second) {
		t.Fatalf("generated nonces invalid: %q, %q", first, second)
	}
	if first == second {
		t.Fatalf("generated identical nonces: %q", first)
	}

	invalid := []string{
		"",
		"short",
		strings.Repeat("a", 31),
		strings.Repeat("a", 33),
		strings.Repeat("A", 32),
		strings.Repeat("g", 32),
		`0123456789abcdef0123456789abcd\f`,
	}
	for _, candidate := range invalid {
		if ValidStopNonce(candidate) {
			t.Errorf("ValidStopNonce(%q) = true, want false", candidate)
		}
	}

	name := StopEventName("S-1-5-21-test-S-1-16-8192-", first)
	if !strings.HasPrefix(name, winapi.KernelObjectNamespacePrefix()) {
		t.Errorf("StopEventName = %q, want prefix %q", name, winapi.KernelObjectNamespacePrefix())
	}
	if !strings.HasSuffix(name, "-"+first) {
		t.Errorf("StopEventName = %q, want suffix -%s", name, first)
	}
}

func TestRunWorkerRejectsInvalidStopNonce(t *testing.T) {
	err := RunWorker(WorkerArgs{
		ControllerPID: uint32(os.Getpid()),
		Created:       1,
		ShellPID:      uint32(os.Getpid()),
		ShellCreated:  1,
		Console:       1,
		StopNonce:     "",
	})
	if err == nil {
		t.Fatal("RunWorker with empty StopNonce succeeded, want error")
	}
	err = RunWorker(WorkerArgs{
		ControllerPID: uint32(os.Getpid()),
		Created:       1,
		ShellPID:      uint32(os.Getpid()),
		ShellCreated:  1,
		Console:       1,
		StopNonce:     "not-a-valid-nonce",
	})
	if err == nil {
		t.Fatal("RunWorker with malformed StopNonce succeeded, want error")
	}
}

func TestOpenVerifiedEventAndIsReadyRejectUntrustedOrMismatchedEvents(t *testing.T) {
	identity, err := winapi.Identity()
	if err != nil {
		t.Fatalf("winapi.Identity: %v", err)
	}
	sa, err := winapi.KernelObjectSecurityAttributes()
	if err != nil {
		t.Fatalf("winapi.KernelObjectSecurityAttributes: %v", err)
	}
	nonceA, err := GenerateStopNonce()
	if err != nil {
		t.Fatalf("GenerateStopNonce: %v", err)
	}
	nonceB, err := GenerateStopNonce()
	if err != nil {
		t.Fatalf("GenerateStopNonce: %v", err)
	}

	// Pre-created untrusted stop event (nil security attributes) must be rejected.
	untrustedStopName := StopEventName(identity, nonceA)
	untrustedStop, err := windows.CreateEvent(nil, 1, 1, winapi.UTF16Ptr(untrustedStopName))
	if err != nil {
		t.Fatalf("CreateEvent(untrusted stop): %v", err)
	}
	if h, err := openVerifiedEvent(untrustedStopName); err == nil {
		_ = windows.CloseHandle(h)
		_ = windows.CloseHandle(untrustedStop)
		t.Fatal("openVerifiedEvent accepted untrusted stop event with nil security attributes")
	}
	_ = windows.CloseHandle(untrustedStop)

	// Trusted stop event with nonceA must be accepted for nonceA and rejected for nonceB.
	trustedStop, err := winapi.CreateExclusiveEvent(sa, 1, 0, untrustedStopName)
	if err != nil {
		t.Fatalf("CreateExclusiveEvent(trusted stop): %v", err)
	}
	defer func() { _ = windows.CloseHandle(trustedStop) }()

	opened, err := openVerifiedEvent(StopEventName(identity, nonceA))
	if err != nil {
		t.Fatalf("openVerifiedEvent(trusted stop): %v", err)
	}
	_ = windows.CloseHandle(opened)

	if h, err := openVerifiedEvent(StopEventName(identity, nonceB)); err == nil {
		_ = windows.CloseHandle(h)
		t.Fatal("openVerifiedEvent opened event with mismatched stop nonce")
	}

	// Pre-created untrusted ready event must not be reported ready by isReady.
	session := ConsoleSession{
		Console: uintptr(0xC0000000 + os.Getpid()),
		Created: uint64(time.Now().UnixNano()),
	}
	readyName := readyEventName(identity, session.Console, session.Created)
	untrustedReady, err := windows.CreateEvent(nil, 1, 0, winapi.UTF16Ptr(readyName))
	if err != nil {
		t.Fatalf("CreateEvent(untrusted ready): %v", err)
	}
	if isReady(session) {
		_ = windows.CloseHandle(untrustedReady)
		t.Fatal("isReady reported true for untrusted pre-created ready event")
	}
	_ = windows.CloseHandle(untrustedReady)

	// Trusted ready event created with explicit SecurityAttributes must be reported ready.
	trustedReady, err := winapi.CreateExclusiveEvent(sa, 1, 0, readyName)
	if err != nil {
		t.Fatalf("CreateExclusiveEvent(trusted ready): %v", err)
	}
	defer func() { _ = windows.CloseHandle(trustedReady) }()
	if !isReady(session) {
		t.Fatal("isReady reported false for trusted ready event")
	}
}

func TestCollectReadyWorkersLatchesReadiness(t *testing.T) {
	sessionA := ConsoleSession{ShellPID: 100, Created: 1000, Shell: "pwsh.exe", Console: 10, Terminal: 1}
	sessionB := ConsoleSession{ShellPID: 200, Created: 2000, Shell: "nu.exe", Console: 20, Terminal: 1}

	workerA := &workerProcess{session: sessionA, process: windows.Handle(101)}
	workerB := &workerProcess{session: sessionB, process: windows.Handle(202)}
	workers := []*workerProcess{workerA, workerB}

	readyState := map[uintptr]bool{
		sessionA.Console: false,
		sessionB.Console: false,
	}
	probeCounts := map[uintptr]int{}
	checkReady := func(session ConsoleSession) bool {
		probeCounts[session.Console]++
		return readyState[session.Console]
	}
	processID := func(handle windows.Handle) (uint32, error) {
		switch handle {
		case windows.Handle(101):
			return 1001, nil
		case windows.Handle(202):
			return 2002, nil
		default:
			return 0, errors.New("unknown handle")
		}
	}

	// Tick 1: neither worker is ready yet; both are probed.
	sessions, pids := collectReadyWorkers(workers, checkReady, processID)
	if len(sessions) != 0 || len(pids) != 0 {
		t.Fatalf("tick 1: sessions=%+v pids=%v, want empty", sessions, pids)
	}
	if probeCounts[sessionA.Console] != 1 || probeCounts[sessionB.Console] != 1 {
		t.Fatalf("tick 1: probeCounts=%v, want A=1 B=1", probeCounts)
	}
	if workerA.ready || workerB.ready {
		t.Fatalf("tick 1: ready flags = (%v, %v), want (false, false)", workerA.ready, workerB.ready)
	}

	// Tick 2: workerA becomes ready; workerB is still starting.
	readyState[sessionA.Console] = true
	sessions, pids = collectReadyWorkers(workers, checkReady, processID)
	if !slices.Equal(sessions, []ConsoleSession{sessionA}) || !slices.Equal(pids, []uint32{1001}) {
		t.Fatalf("tick 2: sessions=%+v pids=%v, want [%+v] [1001]", sessions, pids, sessionA)
	}
	if probeCounts[sessionA.Console] != 2 || probeCounts[sessionB.Console] != 2 {
		t.Fatalf("tick 2: probeCounts=%v, want A=2 B=2", probeCounts)
	}
	if !workerA.ready || workerB.ready {
		t.Fatalf("tick 2: ready flags = (%v, %v), want (true, false)", workerA.ready, workerB.ready)
	}

	// Tick 3: workerA must skip probing (latched); workerB becomes ready.
	readyState[sessionB.Console] = true
	sessions, pids = collectReadyWorkers(workers, checkReady, processID)
	if !slices.Equal(sessions, []ConsoleSession{sessionA, sessionB}) || !slices.Equal(pids, []uint32{1001, 2002}) {
		t.Fatalf("tick 3: sessions=%+v pids=%v, want [A B] [1001 2002]", sessions, pids)
	}
	if probeCounts[sessionA.Console] != 2 || probeCounts[sessionB.Console] != 3 {
		t.Fatalf("tick 3: probeCounts=%v, want A=2 B=3", probeCounts)
	}
	if !workerA.ready || !workerB.ready {
		t.Fatalf("tick 3: ready flags = (%v, %v), want (true, true)", workerA.ready, workerB.ready)
	}

	// Ticks 4-6: steady state; neither latched worker is probed again.
	for tick := 4; tick <= 6; tick++ {
		sessions, pids = collectReadyWorkers(workers, checkReady, processID)
		if !slices.Equal(sessions, []ConsoleSession{sessionA, sessionB}) || !slices.Equal(pids, []uint32{1001, 2002}) {
			t.Fatalf("tick %d: sessions=%+v pids=%v, want [A B] [1001 2002]", tick, sessions, pids)
		}
	}
	if probeCounts[sessionA.Console] != 2 || probeCounts[sessionB.Console] != 3 {
		t.Fatalf("steady state: probeCounts=%v, want A=2 B=3", probeCounts)
	}
}
