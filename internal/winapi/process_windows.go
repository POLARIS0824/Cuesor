//go:build windows

package winapi

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/POLARIS0824/Cuesor/internal/ime"
)

// ConsoleWindow returns the window handle of the attached console, or 0.
func ConsoleWindow() windows.HWND {
	r1, _, _ := procGetConsoleWindow.Call()
	return windows.HWND(r1)
}

// TerminalHostForConsole returns the root owner of console, or 0.
func TerminalHostForConsole(console windows.HWND) windows.HWND {
	if console == 0 {
		return 0
	}
	r1, _, _ := procGetAncestor.Call(uintptr(console), gaRootOwner)
	return windows.HWND(r1)
}

// TerminalHost returns the root owner of the attached console window.
func TerminalHost() windows.HWND {
	return TerminalHostForConsole(ConsoleWindow())
}

func ClassName(hwnd windows.HWND) string {
	var buffer [256]uint16
	copied, _ := windows.GetClassName(hwnd, &buffer[0], int32(len(buffer)))
	if copied <= 0 {
		return ""
	}
	return windows.UTF16ToString(buffer[:copied])
}

func ProcessName(hwnd windows.HWND) (string, bool) {
	var pid uint32
	windows.GetWindowThreadProcessId(hwnd, &pid)
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", false
	}
	defer closeHandle(handle)
	var buffer [2048]uint16
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return "", false
	}
	path := windows.UTF16ToString(buffer[:size])
	if index := strings.LastIndexAny(path, `\/`); index >= 0 {
		path = path[index+1:]
	}
	return path, path != ""
}

// IsTerminalHost reports whether hwnd is the Windows Terminal host window.
// When lookupName is non-nil, it resolves the window's process name from
// lookupName(pid) before falling back to opening the host process handle.
func IsTerminalHost(hwnd windows.HWND, lookupName func(pid uint32) (string, bool)) bool {
	if hwnd == 0 {
		return false
	}
	if ClassName(hwnd) != "CASCADIA_HOSTING_WINDOW_CLASS" {
		return false
	}
	if lookupName != nil {
		var pid uint32
		windows.GetWindowThreadProcessId(hwnd, &pid)
		if pid != 0 {
			if name, ok := lookupName(pid); ok {
				return strings.EqualFold(name, "WindowsTerminal.exe")
			}
		}
	}
	name, ok := ProcessName(hwnd)
	return ok && strings.EqualFold(name, "WindowsTerminal.exe")
}

// IsTerminal reports whether hwnd is the Windows Terminal host window.
func IsTerminal(hwnd windows.HWND) bool {
	return IsTerminalHost(hwnd, nil)
}

// ProcessElevated reports whether pid runs with an elevated token.
func ProcessElevated(pid uint32) (bool, error) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false, err
	}
	defer closeHandle(handle)
	var token windows.Token
	if err := windows.OpenProcessToken(handle, windows.TOKEN_QUERY, &token); err != nil {
		return false, err
	}
	defer token.Close()
	return token.IsElevated(), nil
}

// Focus describes the foreground window's focused child and keyboard layout.
type Focus struct {
	Foreground windows.HWND
	Focused    windows.HWND
	ThreadID   uint32
	Layout     uintptr
}

// CurrentFocus samples the foreground window and its focused child.
func CurrentFocus() (Focus, bool) {
	foreground := windows.GetForegroundWindow()
	if foreground == 0 {
		return Focus{}, false
	}
	threadID, _ := windows.GetWindowThreadProcessId(foreground, nil)
	focused := foreground
	var info windows.GUIThreadInfo
	info.Size = uint32(unsafe.Sizeof(info))
	if err := windows.GetGUIThreadInfo(threadID, &info); err == nil {
		if info.Focus != 0 {
			focused = info.Focus
		} else if info.Active != 0 {
			focused = info.Active
		}
	}
	focusThread, _ := windows.GetWindowThreadProcessId(focused, nil)
	actualThread := focusThread
	if actualThread == 0 {
		actualThread = threadID
	}
	return Focus{
		Foreground: foreground,
		Focused:    focused,
		ThreadID:   actualThread,
		Layout:     uintptr(windows.GetKeyboardLayout(actualThread)),
	}, true
}

func immGetDefaultIMEWnd(hwnd windows.HWND) windows.HWND {
	r1, _, _ := procImmGetDefaultIMEWnd.Call(uintptr(hwnd))
	return windows.HWND(r1)
}

func query(hwnd windows.HWND, command uintptr) (uintptr, bool) {
	var result uintptr
	r1, _, _ := procSendMessageTimeoutW.Call(
		uintptr(hwnd),
		wmImeControl,
		command,
		0,
		smtoAbortIfHung|smtoErrorOnExit,
		25,
		uintptr(unsafe.Pointer(&result)),
	)
	if r1 == 0 {
		return 0, false
	}
	return result, true
}

// Sample is one reading of the foreground focus and, when the console host is
// the Windows Terminal foreground window, its IME mode.
type Sample struct {
	Focus *Focus
	Mode  ime.Mode
}

// WindowSampler caches the last verified Windows Terminal host handle so
// repeated polls avoid redundant IsTerminal process queries.
type WindowSampler struct {
	verifiedHost  windows.HWND
	currentFocus  func() (Focus, bool)
	isTerminal    func(windows.HWND) bool
	defaultIMEWnd func(windows.HWND) windows.HWND
	queryIME      func(windows.HWND, uintptr) (uintptr, bool)
}

// NewWindowSampler returns a WindowSampler pre-seeded with an already verified
// Windows Terminal host handle (or 0 if none has been verified yet).
func NewWindowSampler(verifiedHost windows.HWND) *WindowSampler {
	return &WindowSampler{
		verifiedHost:  verifiedHost,
		currentFocus:  CurrentFocus,
		isTerminal:    IsTerminal,
		defaultIMEWnd: immGetDefaultIMEWnd,
		queryIME:      query,
	}
}

// Sample samples the IME mode of the foreground window only when host is that
// foreground Windows Terminal window.
func (s *WindowSampler) Sample(host windows.HWND) Sample {
	result := Sample{Mode: ime.Unknown}
	if host == 0 {
		return result
	}
	currentFocus := s.currentFocus
	if currentFocus == nil {
		currentFocus = CurrentFocus
	}
	focus, ok := currentFocus()
	if !ok {
		return result
	}
	result.Focus = &focus
	if host != focus.Foreground {
		return result
	}
	if host != s.verifiedHost {
		isTerminal := s.isTerminal
		if isTerminal == nil {
			isTerminal = IsTerminal
		}
		if !isTerminal(host) {
			return result
		}
		s.verifiedHost = host
	}
	language := uint16(focus.Layout & 0xFFFF)
	var open, conversion *uintptr
	queriedIME := false
	if language == 0x0804 {
		defaultIMEWnd := s.defaultIMEWnd
		if defaultIMEWnd == nil {
			defaultIMEWnd = immGetDefaultIMEWnd
		}
		imeWnd := defaultIMEWnd(focus.Focused)
		if imeWnd != 0 {
			queryIME := s.queryIME
			if queryIME == nil {
				queryIME = query
			}
			queriedIME = true
			if value, ok := queryIME(imeWnd, imcGetOpenStatus); ok {
				open = &value
				if value != 0 {
					if value, ok := queryIME(imeWnd, imcGetConversionMode); ok {
						conversion = &value
					}
				}
			}
		}
	}
	if queriedIME {
		if after, ok := currentFocus(); !ok || after != focus {
			return result
		}
	}
	result.Mode = ime.Classify(language, open, conversion)
	return result
}

// SampleWindow samples the IME mode of the foreground window only when host
// is that foreground Windows Terminal window.
func SampleWindow(host windows.HWND) Sample {
	return NewWindowSampler(0).Sample(host)
}

// ConsoleProcesses lists the processes attached to the current console. The
// calling process is included.
func ConsoleProcesses() []uint32 {
	buffer := make([]uint32, 64)
	r1, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	count := int(r1)
	if count == 0 {
		return nil
	}
	if count > len(buffer) {
		buffer = make([]uint32, count)
		r1, _, _ = procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
		count = int(r1)
		if count > len(buffer) {
			count = len(buffer)
		}
	}
	return buffer[:count]
}

// ShowError shows a modal error message box.
func ShowError(message string) {
	r1, _, _ := procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr(message))),
		uintptr(unsafe.Pointer(utf16Ptr("Cuesor"))),
		mbIconError|mbOK,
	)
	_ = r1
}

type identityCache struct {
	mu       sync.Mutex
	cached   bool
	value    string
	resolver func() (string, error)
}

func (c *identityCache) get() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cached {
		return c.value, nil
	}
	resolver := c.resolver
	if resolver == nil {
		resolver = queryIdentity
	}
	value, err := resolver()
	if err != nil {
		return "", err
	}
	c.value = value
	c.cached = true
	return value, nil
}

var processIdentity = &identityCache{resolver: queryIdentity}

// Identity scopes mutex and event names to the current user and integrity
// level, as the Rust engine did.
func Identity() (string, error) {
	return processIdentity.get()
}

func queryIdentity() (string, error) {
	current, err := windows.GetCurrentProcess()
	if err != nil {
		return "", err
	}
	var token windows.Token
	if err := windows.OpenProcessToken(current, windows.TOKEN_QUERY, &token); err != nil {
		return "", err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	var size uint32
	_ = windows.GetTokenInformation(token, windows.TokenIntegrityLevel, nil, 0, &size)
	if size == 0 {
		return "", errors.New("could not determine token information size")
	}
	buffer := make([]byte, size)
	if err := windows.GetTokenInformation(token, windows.TokenIntegrityLevel, &buffer[0], size, &size); err != nil {
		return "", err
	}
	label := (*windows.Tokenmandatorylabel)(unsafe.Pointer(&buffer[0]))
	integrity := ""
	if label.Label.Sid != nil {
		integrity = label.Label.Sid.String()
	}
	return user.User.Sid.String() + "-" + integrity + "-", nil
}

// ConsoleLease elects one worker per console. The bool is false when another
// worker already owns the console.
func ConsoleLease() (windows.Handle, bool, error) {
	identity, err := Identity()
	if err != nil {
		return 0, false, err
	}
	name := fmt.Sprintf(`Local\Cuesor-console-%s-%d`, identity, uintptr(ConsoleWindow()))
	handle, err := windows.CreateMutex(nil, false, utf16Ptr(name))
	if err != nil {
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			closeHandle(handle)
			return 0, false, nil
		}
		return 0, false, err
	}
	return handle, true, nil
}

func OpenShellProcess(pid uint32) (windows.Handle, error) {
	return windows.OpenProcess(processSynchronize|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
}

func CreatedAt(handle windows.Handle) (uint64, error) {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &created, &exited, &kernel, &user); err != nil {
		return 0, err
	}
	return uint64(created.HighDateTime)<<32 | uint64(created.LowDateTime), nil
}

// ProcessCreatedAt opens pid and returns its creation time.
func ProcessCreatedAt(pid uint32) (uint64, error) {
	handle, err := OpenShellProcess(pid)
	if err != nil {
		return 0, err
	}
	defer closeHandle(handle)
	return CreatedAt(handle)
}

// SpawnHidden starts executable with arguments in a hidden process that
// inherits no handles, returning a waitable process handle.
func SpawnHidden(arguments []string) (windows.Handle, error) {
	if len(arguments) == 0 {
		return 0, errors.New("missing executable")
	}
	executable, err := windows.UTF16PtrFromString(arguments[0])
	if err != nil {
		return 0, err
	}
	commandLine := CommandLine(arguments)
	var startup windows.StartupInfo
	startup.Cb = uint32(unsafe.Sizeof(startup))
	var process windows.ProcessInformation
	if err := windows.CreateProcess(
		executable,
		&commandLine[0],
		nil,
		nil,
		false,
		windows.CREATE_NO_WINDOW,
		nil,
		nil,
		&startup,
		&process,
	); err != nil {
		return 0, err
	}
	closeHandle(process.Thread)
	return process.Process, nil
}

// CommandLine quotes every argument the way the Rust engine did, preserving
// spaces and trailing backslashes, and terminates with NUL.
func CommandLine(arguments []string) []uint16 {
	var output []uint16
	for index, argument := range arguments {
		if index != 0 {
			output = append(output, ' ')
		}
		output = append(output, '"')
		slashes := 0
		for _, unit := range utf16Encode(argument) {
			if unit == '\\' {
				slashes++
				continue
			}
			count := slashes
			if unit == '"' {
				count = slashes*2 + 1
			}
			for i := 0; i < count; i++ {
				output = append(output, '\\')
			}
			output = append(output, unit)
			slashes = 0
		}
		for i := 0; i < slashes*2; i++ {
			output = append(output, '\\')
		}
		output = append(output, '"')
	}
	output = append(output, 0)
	return output
}

// WaitForProcess waits up to timeoutMs for pid to exit. Missing processes
// return immediately.
func WaitForProcess(pid uint32, timeoutMs uint32) {
	if pid == uint32(os.Getpid()) {
		return
	}
	handle, err := windows.OpenProcess(synchronize, false, pid)
	if err != nil {
		return
	}
	defer closeHandle(handle)
	_, _ = windows.WaitForSingleObject(handle, timeoutMs)
}

// RestartElevated starts this executable elevated, waiting for the current
// instance to exit first.
func RestartElevated() error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	args := fmt.Sprintf("--wait-for %d", os.Getpid())
	for _, arg := range os.Args[1:] {
		if arg == "--background" {
			args += " --background"
		}
	}
	if err := windows.ShellExecute(
		0,
		utf16Ptr("runas"),
		utf16Ptr(executable),
		utf16Ptr(args),
		nil,
		1, // SW_SHOWNORMAL
	); err != nil {
		return err
	}
	return nil
}

const (
	runKey    = `Software\Microsoft\Windows\CurrentVersion\Run`
	layersKey = `Software\Microsoft\Windows NT\CurrentVersion\AppCompatFlags\Layers`
)

// SetAutoStart writes or removes the HKCU Run entry, keeping the "Cuesor"
// value name used by earlier releases.
func SetAutoStart(enabled bool, executable string) error {
	if enabled {
		key, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer key.Close()
		return key.SetStringValue("Cuesor", `"`+executable+`" --background`)
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer key.Close()
	err = key.DeleteValue("Cuesor")
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

// SetRunAsAdmin writes or removes the RUNASADMIN compatibility layer for the
// executable.
func SetRunAsAdmin(enabled bool, executable string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, layersKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if enabled {
		return key.SetStringValue(executable, "~ RUNASADMIN")
	}
	err = key.DeleteValue(executable)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

// ProcessEntry is one process from a Toolhelp snapshot.
type ProcessEntry struct {
	PID       uint32
	ParentPID uint32
	Name      string
}

// SnapshotProcesses lists all processes. Iteration errors simply end the list,
// as in the Rust engine.
func SnapshotProcesses() ([]ProcessEntry, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer closeHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	var processes []ProcessEntry
	next := windows.Process32First(snapshot, &entry)
	for next == nil {
		processes = append(processes, ProcessEntry{
			PID:       entry.ProcessID,
			ParentPID: entry.ParentProcessID,
			Name:      windows.UTF16ToString(entry.ExeFile[:]),
		})
		next = windows.Process32Next(snapshot, &entry)
	}
	return processes, nil
}
