//go:build windows

// Package winapi holds the thin Win32 wrappers Cuesor needs: console
// attachment and output, IME sampling, process discovery and spawning,
// elevation, registry entries, and message boxes. Everything is called
// through golang.org/x/sys/windows or syscall, without cgo.
package winapi

import (
	"errors"
	"syscall"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

const (
	gaRootOwner = 3

	wmImeControl          = 0x0283
	imcGetConversionMode  = 0x0001
	imcGetOpenStatus      = 0x0005
	smtoAbortIfHung       = 0x0002
	smtoErrorOnExit       = 0x0020
	processedOutput       = 0x0001
	virtualTerminalOutput = 0x0004
	processSynchronize    = 0x00100000
	synchronize           = 0x00100000
	mbIconError           = 0x00000010
	mbOK                  = 0x00000000
)

// WaitTimeout is the value WaitForSingleObject and WaitForMultipleObjects
// return when the wait elapsed.
const WaitTimeout uint32 = 258

var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")
	imm32    = windows.NewLazySystemDLL("imm32.dll")

	procAttachConsole              = kernel32.NewProc("AttachConsole")
	procFreeConsole                = kernel32.NewProc("FreeConsole")
	procGetConsoleWindow           = kernel32.NewProc("GetConsoleWindow")
	procGetConsoleProcessList      = kernel32.NewProc("GetConsoleProcessList")
	procSetConsoleCtrlHandler      = kernel32.NewProc("SetConsoleCtrlHandler")
	procCreateBoundaryDescriptorW  = kernel32.NewProc("CreateBoundaryDescriptorW")
	procAddSIDToBoundaryDescriptor = kernel32.NewProc("AddSIDToBoundaryDescriptor")
	procDeleteBoundaryDescriptor   = kernel32.NewProc("DeleteBoundaryDescriptor")
	procCreatePrivateNamespaceW    = kernel32.NewProc("CreatePrivateNamespaceW")
	procOpenPrivateNamespaceW      = kernel32.NewProc("OpenPrivateNamespaceW")
	procClosePrivateNamespace      = kernel32.NewProc("ClosePrivateNamespace")
	procSendMessageTimeoutW        = user32.NewProc("SendMessageTimeoutW")
	procGetAncestor                = user32.NewProc("GetAncestor")
	procImmGetDefaultIMEWnd        = imm32.NewProc("ImmGetDefaultIMEWnd")
	procMessageBoxW                = user32.NewProc("MessageBoxW")
)

func callFailed(r1 uintptr, lastErr error) error {
	if lastErr == nil {
		return errors.New("windows call failed")
	}
	if errno, ok := lastErr.(syscall.Errno); ok && errno == 0 {
		return errors.New("windows call failed")
	}
	return lastErr
}

func closeHandle(h windows.Handle) {
	if h != 0 && h != windows.InvalidHandle {
		_ = windows.CloseHandle(h)
	}
}

func utf16Ptr(s string) *uint16 {
	ptr, _ := windows.UTF16PtrFromString(s)
	return ptr
}

// UTF16Ptr returns a NUL-terminated UTF-16 copy of s.
func UTF16Ptr(s string) *uint16 { return utf16Ptr(s) }

func utf16Encode(s string) []uint16 {
	return utf16.Encode([]rune(s))
}
