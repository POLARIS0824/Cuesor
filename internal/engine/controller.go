//go:build windows

package engine

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"golang.org/x/sys/windows"

	"github.com/POLARIS0824/Cuesor/internal/settings"
	"github.com/POLARIS0824/Cuesor/internal/winapi"
)

// ControllerOptions configures the in-process controller loop.
type ControllerOptions struct {
	ControllerPID    uint32
	Created          uint64
	Directory        string
	ControllerHandle windows.Handle
	StopEvent        windows.Handle
	OnStatus         func(RuntimeStatus)
}

type workerProcess struct {
	session ConsoleSession
	process windows.Handle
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
		for _, worker := range workers {
			_, _ = windows.WaitForSingleObject(worker.process, 1500)
			_ = windows.CloseHandle(worker.process)
		}
	}()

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
			_ = windows.CloseHandle(worker.process)
			return true
		})

		var errorsList []string
		var elevatedTerminalPIDs []uint32

		report, discoverErr := DiscoverReport()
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
				}
				process, err := winapi.SpawnHidden(arguments)
				if err != nil {
					errorsList = append(errorsList, err.Error())
					continue
				}
				workers = append(workers, &workerProcess{session: discovered, process: process})
			}
		}
		if message := takeWorkerError(opts.Directory, opts.ControllerPID); message != "" {
			errorsList = append(errorsList, message)
		}

		var activeSessions []ConsoleSession
		var workerPIDs []uint32
		for _, worker := range workers {
			if !isReady(worker.session) {
				continue
			}
			activeSessions = append(activeSessions, worker.session)
			if pid, err := windows.GetProcessId(worker.process); err == nil {
				workerPIDs = append(workerPIDs, pid)
			}
		}
		status := RuntimeStatus{
			ControllerPID:        opts.ControllerPID,
			Sessions:             normalizeSession(activeSessions),
			WorkerPIDs:           normalizeUint32(workerPIDs),
			Errors:               normalizeStrings(errorsList),
			ElevatedTerminalPIDs: normalizeUint32(elevatedTerminalPIDs),
		}
		// Status reporting is best-effort. A transient file lock must not stop
		// the controller and leave the UI reporting a dead background service.
		_ = settings.WriteJSON(filepath.Join(opts.Directory, "runtime.json"), status)
		if opts.OnStatus != nil {
			opts.OnStatus(status)
		}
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
