//go:build windows

package settings

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ErrReparsePoint is returned when a directory, ancestor component, or file
// carries FILE_ATTRIBUTE_REPARSE_POINT (such as an NTFS junction or symlink).
var ErrReparsePoint = errors.New("path is a reparse point")

const (
	fileDispositionFlagDelete         = 0x00000001
	fileDispositionFlagPosixSemantics = 0x00000002
)

type fileDispositionInfo struct {
	DeleteFile byte
}

type fileDispositionInfoEx struct {
	Flags uint32
}

const (
	reparseSafeDirFlags = windows.FILE_FLAG_BACKUP_SEMANTICS | windows.FILE_FLAG_OPEN_REPARSE_POINT
	reparseShareAll     = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
)

// ValidateDirectory verifies that dir and every ancestor component beneath its
// volume root exist as real directories and do not carry
// FILE_ATTRIBUTE_REPARSE_POINT.
func ValidateDirectory(dir string) error {
	return walkDirectory(dir, false)
}

// ensureSafeDirectory validates existing ancestor components of dir against
// reparse points and creates any missing trailing directory components one by
// one without following junctions or symlinks.
func ensureSafeDirectory(dir string) error {
	return walkDirectory(dir, true)
}

func walkDirectory(dir string, createMissing bool) error {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	cleanDir := filepath.Clean(absDir)
	vol := filepath.VolumeName(cleanDir)
	rest := strings.TrimPrefix(cleanDir, vol)
	trimmed := strings.TrimLeft(rest, `\/`)
	if trimmed == "" {
		root := vol + string(os.PathSeparator)
		return verifyDirectoryEntry(root)
	}

	parts := strings.Split(trimmed, string(os.PathSeparator))
	current := vol + string(os.PathSeparator)
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if strings.HasSuffix(current, string(os.PathSeparator)) {
			current += part
		} else {
			current += string(os.PathSeparator) + part
		}
		err := verifyDirectoryEntry(current)
		if err == nil {
			continue
		}
		if createMissing && isNotExistError(err) {
			ptr, ptrErr := windows.UTF16PtrFromString(current)
			if ptrErr != nil {
				return ptrErr
			}
			if mkErr := windows.CreateDirectory(ptr, nil); mkErr != nil && !errors.Is(mkErr, windows.ERROR_ALREADY_EXISTS) {
				return mkErr
			}
			if verifyErr := verifyDirectoryEntry(current); verifyErr != nil {
				return verifyErr
			}
			continue
		}
		return err
	}
	return nil
}

func verifyDirectoryEntry(path string) error {
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	handle, err := windows.CreateFile(
		ptr,
		0,
		reparseShareAll,
		nil,
		windows.OPEN_EXISTING,
		reparseSafeDirFlags,
		0,
	)
	if err != nil {
		return err
	}
	var info windows.ByHandleFileInformation
	infoErr := windows.GetFileInformationByHandle(handle, &info)
	_ = windows.CloseHandle(handle)
	if infoErr != nil {
		return infoErr
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fmt.Errorf("%w: %s", ErrReparsePoint, path)
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return fmt.Errorf("path is not a directory: %s", path)
	}
	return nil
}

// verifyRegularFileOrNotExist checks that path either does not exist or refers
// to a regular file (neither a reparse point nor a directory).
func verifyRegularFileOrNotExist(path string) error {
	handle, err := OpenSafeRegularFile(path, 0, reparseShareAll)
	if err != nil {
		if isNotExistError(err) {
			return nil
		}
		return err
	}
	_ = windows.CloseHandle(handle)
	return nil
}

// regularFileExists reports whether path exists as a regular file, rejecting
// reparse points and directories.
func regularFileExists(path string) (bool, error) {
	handle, err := OpenSafeRegularFile(path, 0, reparseShareAll)
	if err != nil {
		if isNotExistError(err) {
			return false, nil
		}
		return false, err
	}
	_ = windows.CloseHandle(handle)
	return true, nil
}

// OpenSafeRegularFile opens an existing regular file using
// FILE_FLAG_OPEN_REPARSE_POINT and rejects reparse points and directories.
func OpenSafeRegularFile(path string, desiredAccess, shareMode uint32) (windows.Handle, error) {
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	handle, err := windows.CreateFile(
		ptr,
		desiredAccess,
		shareMode,
		nil,
		windows.OPEN_EXISTING,
		reparseSafeDirFlags,
		0,
	)
	if err != nil {
		return 0, err
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		_ = windows.CloseHandle(handle)
		return 0, err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		_ = windows.CloseHandle(handle)
		return 0, fmt.Errorf("%w: %s", ErrReparsePoint, path)
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		_ = windows.CloseHandle(handle)
		return 0, fmt.Errorf("path is a directory: %s", path)
	}
	return handle, nil
}

// MarkHandleForDelete marks an open handle (opened with DELETE access) for
// deletion via SetFileInformationByHandle. It attempts POSIX delete semantics
// first so open readers do not leave entries behind in the directory, then
// falls back to standard FileDispositionInfo.
func MarkHandleForDelete(handle windows.Handle) error {
	ex := fileDispositionInfoEx{
		Flags: fileDispositionFlagDelete | fileDispositionFlagPosixSemantics,
	}
	err := windows.SetFileInformationByHandle(
		handle,
		windows.FileDispositionInfoEx,
		(*byte)(unsafe.Pointer(&ex)),
		uint32(unsafe.Sizeof(ex)),
	)
	if err == nil {
		return nil
	}
	info := fileDispositionInfo{DeleteFile: 1}
	return windows.SetFileInformationByHandle(
		handle,
		windows.FileDispositionInfo,
		(*byte)(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	)
}

func deleteSafeFile(path string) error {
	handle, err := OpenSafeRegularFile(path, windows.DELETE, reparseShareAll)
	if err != nil {
		if isNotExistError(err) {
			return nil
		}
		return err
	}
	delErr := MarkHandleForDelete(handle)
	_ = windows.CloseHandle(handle)
	return delErr
}

func isNotExistError(err error) bool {
	return errors.Is(err, windows.ERROR_FILE_NOT_FOUND) ||
		errors.Is(err, windows.ERROR_PATH_NOT_FOUND)
}
