//go:build windows

package engine

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"golang.org/x/sys/windows"

	"github.com/POLARIS0824/Cuesor/internal/settings"
	"github.com/POLARIS0824/Cuesor/internal/winapi"
)

const (
	workerShutdownTimeout = 1500 * time.Millisecond
	// Win32 MAXIMUM_WAIT_OBJECTS limit for WaitForMultipleObjects.
	maximumWaitObjects = 64
)

// ControllerOptions configures the in-process controller loop.
type ControllerOptions struct {
	ControllerPID    uint32
	Created          uint64
	Directory        string
	ControllerHandle windows.Handle
	StopEvent        windows.Handle
	StopNonce        string
	OnStatus         func(RuntimeStatus)
}

type workerProcess struct {
	session ConsoleSession
	process windows.Handle
	ready   bool
}

func collectReadyWorkers(
	workers []*workerProcess,
	checkReady func(ConsoleSession) bool,
	processID func(windows.Handle) (uint32, error),
) ([]ConsoleSession, []uint32) {
	var activeSessions []ConsoleSession
	var workerPIDs []uint32
	for _, worker := range workers {
		if worker == nil {
			continue
		}
		if !worker.ready {
			if !checkReady(worker.session) {
				continue
			}
			worker.ready = true
		}
		activeSessions = append(activeSessions, worker.session)
		if pid, err := processID(worker.process); err == nil {
			workerPIDs = append(workerPIDs, pid)
		}
	}
	return activeSessions, workerPIDs
}

func runtimeStatusEqual(a, b RuntimeStatus) bool {
	return a.ControllerPID == b.ControllerPID &&
		slices.Equal(a.Sessions, b.Sessions) &&
		slices.Equal(a.WorkerPIDs, b.WorkerPIDs) &&
		slices.Equal(a.Errors, b.Errors) &&
		slices.Equal(a.ElevatedTerminalPIDs, b.ElevatedTerminalPIDs)
}

func cloneRuntimeStatus(status RuntimeStatus) RuntimeStatus {
	return RuntimeStatus{
		ControllerPID:        status.ControllerPID,
		Sessions:             slices.Clone(status.Sessions),
		WorkerPIDs:           slices.Clone(status.WorkerPIDs),
		Errors:               slices.Clone(status.Errors),
		ElevatedTerminalPIDs: slices.Clone(status.ElevatedTerminalPIDs),
	}
}

type statusPublisher struct {
	write        func(RuntimeStatus) error
	onStatus     func(RuntimeStatus)
	hasWritten   bool
	lastWritten  RuntimeStatus
	hasNotified  bool
	lastNotified RuntimeStatus
}

func (p *statusPublisher) publish(status RuntimeStatus) {
	if p.write != nil && (!p.hasWritten || !runtimeStatusEqual(p.lastWritten, status)) {
		if err := p.write(status); err == nil {
			p.lastWritten = cloneRuntimeStatus(status)
			p.hasWritten = true
		}
	}
	if p.onStatus != nil && (!p.hasNotified || !runtimeStatusEqual(p.lastNotified, status)) {
		p.onStatus(status)
		p.lastNotified = cloneRuntimeStatus(status)
		p.hasNotified = true
	}
}

type waitBatchFunc func(handles []windows.Handle, waitAll bool, timeoutMs uint32) (uint32, error)
type closeHandleFunc func(handle windows.Handle) error

func remainingMilliseconds(d time.Duration) uint32 {
	if d <= 0 {
		return 0
	}
	ms := d.Milliseconds()
	if ms == 0 {
		return 1
	}
	if ms > math.MaxUint32 {
		return math.MaxUint32
	}
	return uint32(ms)
}

func waitForWorkersAndClose(
	workers []*workerProcess,
	timeout time.Duration,
	now func() time.Time,
	waitBatch waitBatchFunc,
	closeHandle closeHandleFunc,
) {
	if len(workers) == 0 {
		return
	}
	valid := make([]windows.Handle, 0, len(workers))
	for _, worker := range workers {
		if worker == nil || worker.process == 0 || worker.process == windows.InvalidHandle {
			continue
		}
		valid = append(valid, worker.process)
	}
	if len(valid) == 0 {
		return
	}
	defer func() {
		for _, handle := range valid {
			_ = closeHandle(handle)
		}
	}()

	deadline := now().Add(timeout)
	for offset := 0; offset < len(valid); offset += maximumWaitObjects {
		remaining := deadline.Sub(now())
		if remaining <= 0 {
			break
		}
		end := min(offset+maximumWaitObjects, len(valid))
		event, _ := waitBatch(valid[offset:end], true, remainingMilliseconds(remaining))
		if event == winapi.WaitTimeout {
			break
		}
	}
}

// RunController discovers sessions, spawns hidden workers, and writes
// runtime.json until controller exits or stop is signaled.
func RunController(opts ControllerOptions) error {
	controller, err := checkedProcess(opts.ControllerPID, opts.Created)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(controller) }()

	var workers []*workerProcess
	defer func() {
		waitForWorkersAndClose(
			workers,
			workerShutdownTimeout,
			time.Now,
			windows.WaitForMultipleObjects,
			windows.CloseHandle,
		)
	}()

	discoverer := newSessionDiscoverer(defaultDiscoveryDeps())
	runtimePath := filepath.Join(opts.Directory, "runtime.json")
	publisher := statusPublisher{
		write: func(status RuntimeStatus) error {
			// Status reporting is best-effort. A transient file lock must not stop
			// the controller and leave the UI reporting a dead background service.
			return settings.WriteJSON(runtimePath, status)
		},
		onStatus: opts.OnStatus,
	}

	for {
		if event, _ := windows.WaitForSingleObject(controller, 0); event != winapi.WaitTimeout {
			break
		}
		// Drop workers that exited.
		workers = slices.DeleteFunc(workers, func(worker *workerProcess) bool {
			event, _ := windows.WaitForSingleObject(worker.process, 0)
			if event == winapi.WaitTimeout {
				return false
			}
			discoverer.evictConsole(worker.session.Console)
			_ = windows.CloseHandle(worker.process)
			return true
		})

		var errorsList []string
		var elevatedTerminalPIDs []uint32

		report, discoverErr := discoverer.discoverReport()
		if discoverErr != nil {
			errorsList = append(errorsList, discoverErr.Error())
		} else {
			elevatedTerminalPIDs = report.ElevatedTerminalPIDs
			for _, discovered := range report.Sessions {
				alreadyRunning := slices.ContainsFunc(workers, func(worker *workerProcess) bool {
					return worker.session.Console == discovered.Console && worker.session.Created == discovered.Created
				})
				if alreadyRunning {
					continue
				}
				executable, err := os.Executable()
				if err != nil {
					errorsList = append(errorsList, err.Error())
					continue
				}
				arguments := []string{
					executable,
					"_auto-worker",
					strconv.FormatUint(uint64(opts.ControllerPID), 10),
					strconv.FormatUint(opts.Created, 10),
					opts.Directory,
					strconv.FormatUint(uint64(discovered.ShellPID), 10),
					strconv.FormatUint(discovered.Created, 10),
					strconv.FormatUint(uint64(discovered.Console), 10),
					opts.StopNonce,
				}
				process, err := winapi.SpawnHidden(arguments)
				if err != nil {
					errorsList = append(errorsList, err.Error())
					continue
				}
				workers = append(workers, &workerProcess{session: discovered, process: process})
				discoverer.markManaged(discovered)
			}
		}
		if message := takeWorkerError(opts.Directory, opts.ControllerPID); message != "" {
			errorsList = append(errorsList, message)
		}

		activeSessions, workerPIDs := collectReadyWorkers(workers, isReady, windows.GetProcessId)
		status := RuntimeStatus{
			ControllerPID:        opts.ControllerPID,
			Sessions:             normalizeSession(activeSessions),
			WorkerPIDs:           normalizeUint32(workerPIDs),
			Errors:               normalizeStrings(errorsList),
			ElevatedTerminalPIDs: normalizeUint32(elevatedTerminalPIDs),
		}
		publisher.publish(status)
		handles := []windows.Handle{controller}
		if opts.StopEvent != 0 {
			handles = append(handles, opts.StopEvent)
		}
		event, err := windows.WaitForMultipleObjects(handles, false, 2000)
		if err != nil || event != winapi.WaitTimeout {
			break
		}
	}
	return nil
}
