//go:build windows

package settings

import (
	"os"

	"golang.org/x/sys/windows"

	"github.com/POLARIS0824/Cuesor/internal/winapi"
)

var (
	currentProcessElevated = func() (bool, error) {
		return winapi.ProcessElevated(uint32(os.Getpid()))
	}
	knownLocalAppData = func() (string, error) {
		return windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	}
)
