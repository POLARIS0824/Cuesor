//go:build windows

package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32        = windows.NewLazySystemDLL("kernel32.dll")
	procReplaceFile = kernel32.NewProc("ReplaceFileW")
)

// withExtension mimics Rust's Path::with_extension for the sibling temporary
// and backup files.
func withExtension(path, ext string) string {
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	current := filepath.Ext(base)
	if current != "" {
		base = strings.TrimSuffix(base, current)
	}
	return filepath.Join(dir, base+"."+ext)
}

func replaceFile(replaced, replacement, backup string) error {
	replacedPtr, err := windows.UTF16PtrFromString(replaced)
	if err != nil {
		return err
	}
	replacementPtr, err := windows.UTF16PtrFromString(replacement)
	if err != nil {
		return err
	}
	backupPtr, err := windows.UTF16PtrFromString(backup)
	if err != nil {
		return err
	}
	r1, _, e1 := procReplaceFile.Call(
		uintptr(unsafe.Pointer(replacedPtr)),
		uintptr(unsafe.Pointer(replacementPtr)),
		uintptr(unsafe.Pointer(backupPtr)),
		0, 0, 0,
	)
	if r1 == 0 {
		if e1 != nil && e1 != syscall.Errno(0) {
			return e1
		}
		return errors.New("ReplaceFileW failed")
	}
	return nil
}

// WriteJSON serializes value pretty-printed and replaces path atomically. It
// keeps the Windows-specific ReplaceFileW and cross-volume fallbacks that the
// Rust engine needed for some profile filesystems.
func WriteJSON(path string, value any) error {
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	pid := os.Getpid()
	temporary := withExtension(path, fmt.Sprintf("%d.tmp", pid))
	if err := os.WriteFile(temporary, data, 0o644); err != nil {
		return err
	}
	from, err := windows.UTF16PtrFromString(temporary)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	err = windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
	if err == nil {
		return nil
	}
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		if _, statErr := os.Stat(path); statErr == nil {
			backup := withExtension(path, fmt.Sprintf("%d.bak", pid))
			if replaceErr := replaceFile(path, temporary, backup); replaceErr != nil {
				return replaceErr
			}
			_ = os.Remove(backup)
			return nil
		}
	}
	if !errors.Is(err, windows.ERROR_NOT_SAME_DEVICE) {
		return err
	}
	// Some profile filesystems report a cross-volume move even for sibling
	// paths. Keep the atomic rename on normal filesystems; allow Windows to
	// copy and delete only for this specific error.
	return windows.MoveFileEx(from, to,
		windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH|windows.MOVEFILE_COPY_ALLOWED)
}
