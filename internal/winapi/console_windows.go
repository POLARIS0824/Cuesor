//go:build windows

package winapi

import (
	"errors"
	"syscall"

	"golang.org/x/sys/windows"
)

// FreeConsole detaches the calling process from its console.
func FreeConsole() {
	_, _, _ = procFreeConsole.Call()
}

// Attach attaches the calling process to pid's console, detaching any console
// it was attached to before.
func Attach(pid uint32) error {
	_, _, _ = procFreeConsole.Call()
	r1, _, lastErr := procAttachConsole.Call(uintptr(pid))
	if r1 == 0 {
		return callFailed(r1, lastErr)
	}
	return nil
}

// WriteSequence writes a VT sequence to CONOUT$ without changing console
// modes. It fails when virtual terminal processing is unavailable.
func WriteSequence(sequence string) error {
	handle, err := windows.CreateFile(
		utf16Ptr("CONOUT$"),
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return err
	}
	defer closeHandle(handle)
	var mode uint32
	if err := windows.GetConsoleMode(handle, &mode); err != nil {
		return err
	}
	required := uint32(processedOutput | virtualTerminalOutput)
	if mode&required != required {
		return errors.New("console VT output is disabled; no console modes were changed")
	}
	buffer := utf16Encode(sequence)
	if len(buffer) == 0 {
		return nil
	}
	var written uint32
	if err := windows.WriteConsole(handle, &buffer[0], uint32(len(buffer)), &written, nil); err != nil {
		return err
	}
	if int(written) != len(buffer) {
		return errors.New("incomplete console write")
	}
	return nil
}

// InstallCtrlHandler registers a console control handler that runs before the
// Go runtime's own handler.
func InstallCtrlHandler(handler uintptr) error {
	r1, _, lastErr := procSetConsoleCtrlHandler.Call(handler, 1)
	if r1 == 0 {
		return callFailed(r1, lastErr)
	}
	return nil
}

// NewCtrlCallback wraps fn as a console control handler callback. Callbacks
// are process-wide and created once.
func NewCtrlCallback(fn func(kind uint32) bool) uintptr {
	return syscall.NewCallback(func(kind uint32) uintptr {
		if fn(kind) {
			return 1
		}
		return 0
	})
}
