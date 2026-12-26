//go:build windows

package engine

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"github.com/POLARIS0824/Cuesor/internal/ime"
	"github.com/POLARIS0824/Cuesor/internal/settings"
	"github.com/POLARIS0824/Cuesor/internal/winapi"
)

// WorkerArgs are the values passed to a hidden `_auto-worker` process.
type WorkerArgs struct {
	ControllerPID uint32
	Created       uint64
	Directory     string
	ShellPID      uint32
	ShellCreated  uint64
	Console       uintptr
	StopNonce     string
}

var (
	ctrlOnce    sync.Once
	ctrlHandler uintptr
)

func consoleCtrlHandler() uintptr {
	ctrlOnce.Do(func() {
		ctrlHandler = winapi.NewCtrlCallback(func(kind uint32) bool {
			// CTRL_C_EVENT and CTRL_BREAK_EVENT belong to the shell, not the
			// worker attached to its console.
			return kind == 0 || kind == 1
		})
	})
	return ctrlHandler
}

// RunWorker attaches to the shell's console and keeps its cursor color in
// sync with the IME mode until the controller, the shell, or the session ends.
func RunWorker(args WorkerArgs) error {
	if !ValidStopNonce(args.StopNonce) {
		return errors.New("invalid stop event nonce")
	}
	controller, err := checkedProcess(args.ControllerPID, args.Created)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(controller) }()
	shell, err := checkedProcess(args.ShellPID, args.ShellCreated)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(shell) }()

	identity, err := winapi.Identity()
	if err != nil {
		return err
	}
	sa, err := winapi.KernelObjectSecurityAttributes()
	if err != nil {
		return err
	}
	mutexName := fmt.Sprintf(`%sCuesor-auto-%s-%d-%d`, winapi.KernelObjectNamespacePrefix(), identity, args.Console, args.ShellCreated)
	mutex, err := winapi.CreateExclusiveMutex(sa, false, mutexName)
	if err != nil {
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return nil
		}
		return err
	}
	defer func() { _ = windows.CloseHandle(mutex) }()

	if err := winapi.Attach(args.ShellPID); err != nil {
		return err
	}
	initialHost := winapi.TerminalHost()
	if uintptr(winapi.ConsoleWindow()) != args.Console || !winapi.IsTerminal(initialHost) {
		return errors.New("console identity changed")
	}
	if err := winapi.InstallCtrlHandler(consoleCtrlHandler()); err != nil {
		return err
	}
	lease, acquired, err := winapi.ConsoleLease()
	if err != nil {
		return err
	}
	if !acquired {
		// Retry discovery after the current console owner exits.
		return nil
	}
	defer func() { _ = windows.CloseHandle(lease) }()

	loader := settings.NewLoader(args.Directory)
	options, err := loader.Load()
	if err != nil {
		return err
	}
	var stop windows.Handle
	if handle, openErr := openVerifiedEvent(StopEventName(identity, args.StopNonce)); openErr == nil {
		stop = handle
		defer func() { _ = windows.CloseHandle(stop) }()
	}
	readyName := readyEventName(identity, args.Console, args.ShellCreated)
	ready, err := winapi.CreateExclusiveEvent(sa, 1, 0, readyName)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(ready) }()

	var state ime.ColorState
	forceReset := !options.Enabled
	forceColor := false
	reload := time.Now()
	handles := []windows.Handle{controller, shell}
	if stop != 0 {
		handles = append(handles, stop)
	}
	sampler := winapi.NewWindowSampler(initialHost)
	for {
		if time.Since(reload) >= 500*time.Millisecond {
			if next, err := loader.Load(); err == nil && next != options {
				forceReset = !next.Enabled
				forceColor = true
				options = next
			}
			reload = time.Now()
		}
		host := winapi.TerminalHost()
		sample := sampler.Sample(host)
		mode := ime.Unknown
		if options.Enabled {
			mode = sample.Mode
		}
		if forceReset {
			if winapi.WriteSequence(ime.ResetCursor) == nil {
				state.Applied(ime.Unknown, uintptr(host))
				forceReset = false
				forceColor = false
			}
		} else {
			var pending ime.Mode
			hasPending := false
			if forceColor && mode != ime.Unknown {
				pending, hasPending = mode, true
			} else {
				pending, hasPending = state.Pending(mode, uintptr(host))
			}
			if hasPending {
				colors, err := options.Colors()
				if err != nil {
					return err
				}
				if winapi.WriteSequence(colors.Sequence(pending)) == nil {
					state.Applied(pending, uintptr(host))
					forceColor = false
				}
			}
		}
		active := sample.Focus != nil && sample.Focus.Foreground == host
		wait := uint32(500)
		if active {
			wait = 100
		}
		event, err := windows.WaitForMultipleObjects(handles, false, wait)
		if err != nil || event != winapi.WaitTimeout {
			break
		}
	}
	if state.IsColored() {
		_ = winapi.WriteSequence(ime.ResetCursor)
	}
	return nil
}
