//go:build windows

package settings

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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

const (
	fileRenameFlagReplaceIfExists = 0x00000001
	fileRenameFlagPosixSemantics  = 0x00000002
	maxRandomNameAttempts         = 16
)

type fileRenameInfo struct {
	ReplaceIfExists uint32
	RootDirectory   windows.Handle
	FileNameLength  uint32
	FileName        [1]uint16
}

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

func randomHex(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func createSafeTempFile(targetPath string) (string, windows.Handle, error) {
	for range maxRandomNameAttempts {
		suffix, err := randomHex(16)
		if err != nil {
			return "", 0, err
		}
		candidate := withExtension(targetPath, suffix+".tmp")
		ptr, err := windows.UTF16PtrFromString(candidate)
		if err != nil {
			return "", 0, err
		}
		handle, err := windows.CreateFile(
			ptr,
			windows.GENERIC_WRITE|windows.DELETE,
			0,
			nil,
			windows.CREATE_NEW,
			windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT,
			0,
		)
		if err != nil {
			if errors.Is(err, windows.ERROR_FILE_EXISTS) || errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
				continue
			}
			return "", 0, err
		}
		var info windows.ByHandleFileInformation
		if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
			_ = MarkHandleForDelete(handle)
			_ = windows.CloseHandle(handle)
			return "", 0, err
		}
		if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			_ = windows.CloseHandle(handle)
			return "", 0, fmt.Errorf("%w: %s", ErrReparsePoint, candidate)
		}
		return candidate, handle, nil
	}
	return "", 0, errors.New("failed to allocate unique temporary filename")
}

func reserveBackupPath(targetPath string) (string, error) {
	for range maxRandomNameAttempts {
		suffix, err := randomHex(16)
		if err != nil {
			return "", err
		}
		candidate := withExtension(targetPath, suffix+".bak")
		exists, err := regularFileExists(candidate)
		if err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
	}
	return "", errors.New("failed to allocate unique backup filename")
}

func writeAllHandle(handle windows.Handle, data []byte) error {
	for len(data) > 0 {
		var written uint32
		if err := windows.WriteFile(handle, data, &written, nil); err != nil {
			return err
		}
		if written == 0 {
			return errors.New("short write to temporary file")
		}
		data = data[written:]
	}
	return nil
}

func renameHandle(handle windows.Handle, targetPath string, class uint32, flags uint32) error {
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return err
	}
	utf16Target, err := windows.UTF16FromString(absTarget)
	if err != nil {
		return err
	}
	nameUnits := utf16Target[:len(utf16Target)-1]
	headerSize := unsafe.Offsetof(fileRenameInfo{}.FileName)
	totalBytes := int(headerSize) + len(utf16Target)*2
	raw := make([]uint64, (totalBytes+7)/8)
	info := (*fileRenameInfo)(unsafe.Pointer(&raw[0]))
	info.ReplaceIfExists = flags
	info.RootDirectory = 0
	info.FileNameLength = uint32(len(nameUnits) * 2)
	dst := unsafe.Slice(&info.FileName[0], len(utf16Target))
	copy(dst, utf16Target)
	return windows.SetFileInformationByHandle(
		handle,
		class,
		(*byte)(unsafe.Pointer(&raw[0])),
		uint32(totalBytes),
	)
}

func renameHandleReplace(handle windows.Handle, targetPath string) error {
	err := renameHandle(
		handle,
		targetPath,
		windows.FileRenameInfoEx,
		fileRenameFlagReplaceIfExists|fileRenameFlagPosixSemantics,
	)
	if err == nil {
		return nil
	}
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) ||
		errors.Is(err, windows.ERROR_NOT_SUPPORTED) ||
		errors.Is(err, windows.ERROR_INVALID_FUNCTION) {
		return renameHandle(handle, targetPath, windows.FileRenameInfo, 1)
	}
	return err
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

// WriteJSON serializes value pretty-printed and replaces path atomically while
// rejecting NTFS junctions and symlinks on the directory chain and target file.
func WriteJSON(path string, value any) error {
	parent := filepath.Dir(path)
	if err := ensureSafeDirectory(parent); err != nil {
		return err
	}
	if err := verifyRegularFileOrNotExist(path); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	temporary, tempHandle, err := createSafeTempFile(path)
	if err != nil {
		return err
	}
	committed := false
	handleClosed := false
	defer func() {
		if !committed {
			if !handleClosed {
				_ = MarkHandleForDelete(tempHandle)
				_ = windows.CloseHandle(tempHandle)
			} else {
				_ = deleteSafeFile(temporary)
			}
			return
		}
		if !handleClosed {
			_ = windows.CloseHandle(tempHandle)
		}
	}()

	if err := writeAllHandle(tempHandle, data); err != nil {
		return err
	}
	if err := windows.FlushFileBuffers(tempHandle); err != nil {
		return err
	}
	if err := ValidateDirectory(parent); err != nil {
		return err
	}
	if err := verifyRegularFileOrNotExist(path); err != nil {
		return err
	}

	err = renameHandleReplace(tempHandle, path)
	if err == nil {
		committed = true
		return nil
	}

	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		exists, existsErr := regularFileExists(path)
		if existsErr != nil {
			return existsErr
		}
		if exists {
			_ = windows.CloseHandle(tempHandle)
			handleClosed = true
			if err := ValidateDirectory(parent); err != nil {
				return err
			}
			if err := verifyRegularFileOrNotExist(path); err != nil {
				return err
			}
			backup, backupErr := reserveBackupPath(path)
			if backupErr != nil {
				return backupErr
			}
			if replaceErr := replaceFile(path, temporary, backup); replaceErr != nil {
				return replaceErr
			}
			committed = true
			_ = deleteSafeFile(backup)
			return nil
		}
	}

	if !errors.Is(err, windows.ERROR_NOT_SAME_DEVICE) {
		return err
	}

	// Some profile filesystems report a cross-volume move even for sibling
	// paths. Keep the atomic rename on normal filesystems; allow Windows to
	// copy and delete only for this specific error.
	_ = windows.CloseHandle(tempHandle)
	handleClosed = true
	if err := ValidateDirectory(parent); err != nil {
		return err
	}
	if err := verifyRegularFileOrNotExist(path); err != nil {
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
	if err := windows.MoveFileEx(from, to,
		windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH|windows.MOVEFILE_COPY_ALLOWED); err != nil {
		return err
	}
	committed = true
	return nil
}
