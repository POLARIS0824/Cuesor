//go:build windows

package winapi

import (
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/POLARIS0824/Cuesor/internal/ime"
)

func TestCommandLinePreservesSpacesAndTrailingBackslashes(t *testing.T) {
	actual := CommandLine([]string{
		`D:\工具 路径\app.exe`,
		"",
		`D:\logs folder\`,
		`a"b`,
	})
	if len(actual) == 0 || actual[len(actual)-1] != 0 {
		t.Fatal("command line is not NUL-terminated")
	}
	got := strings.TrimSuffix(utf16ToString(actual[:len(actual)-1]), "\x00")
	want := `"D:\工具 路径\app.exe" "" "D:\logs folder\\" "a\"b"`
	if got != want {
		t.Errorf("CommandLine = %q, want %q", got, want)
	}
}

func utf16ToString(units []uint16) string {
	var b strings.Builder
	for _, u := range units {
		if u == 0 {
			break
		}
		b.WriteRune(rune(u))
	}
	return b.String()
}

func TestIdentityIsNonEmpty(t *testing.T) {
	identity, err := Identity()
	if err != nil {
		t.Fatal(err)
	}
	if identity == "" || !strings.HasSuffix(identity, "-") {
		t.Errorf("identity = %q", identity)
	}
}

func TestCurrentProcessIsNotElevatedOrIs(t *testing.T) {
	elevated, err := ProcessElevated(uint32(processID()))
	if err != nil {
		t.Fatal(err)
	}
	_ = elevated
}

func processID() int { return os.Getpid() }

func TestWindowSamplerSteadyStateNonChinese(t *testing.T) {
	const host = windows.HWND(0x1001)
	focus := Focus{
		Foreground: host,
		Focused:    windows.HWND(0x1002),
		ThreadID:   42,
		Layout:     0x04090409,
	}

	var focusCalls, terminalCalls, imeWndCalls, queryCalls int
	sampler := NewWindowSampler(host)
	sampler.currentFocus = func() (Focus, bool) {
		focusCalls++
		return focus, true
	}
	sampler.isTerminal = func(windows.HWND) bool {
		terminalCalls++
		return true
	}
	sampler.defaultIMEWnd = func(windows.HWND) windows.HWND {
		imeWndCalls++
		return windows.HWND(0x2001)
	}
	sampler.queryIME = func(windows.HWND, uintptr) (uintptr, bool) {
		queryCalls++
		return 1, true
	}

	for tick := 1; tick <= 3; tick++ {
		sample := sampler.Sample(host)
		if sample.Mode != ime.Latin {
			t.Fatalf("tick %d: Mode = %v, want %v", tick, sample.Mode, ime.Latin)
		}
		if sample.Focus == nil || *sample.Focus != focus {
			t.Fatalf("tick %d: Focus = %+v, want %+v", tick, sample.Focus, focus)
		}
	}

	if terminalCalls != 0 {
		t.Errorf("isTerminal calls = %d, want 0", terminalCalls)
	}
	if focusCalls != 3 {
		t.Errorf("currentFocus calls = %d, want 3 (1 per tick)", focusCalls)
	}
	if imeWndCalls != 0 {
		t.Errorf("defaultIMEWnd calls = %d, want 0", imeWndCalls)
	}
	if queryCalls != 0 {
		t.Errorf("queryIME calls = %d, want 0", queryCalls)
	}
}

func TestWindowSamplerTabTearOffCachesNewHost(t *testing.T) {
	const (
		host1 = windows.HWND(0x1001)
		host2 = windows.HWND(0x2002)
	)
	current := Focus{
		Foreground: host2,
		Focused:    windows.HWND(0x2003),
		ThreadID:   99,
		Layout:     0x04090409,
	}

	var terminalCalls int
	var checked []windows.HWND
	sampler := NewWindowSampler(host1)
	sampler.currentFocus = func() (Focus, bool) {
		return current, true
	}
	sampler.isTerminal = func(hwnd windows.HWND) bool {
		terminalCalls++
		checked = append(checked, hwnd)
		return hwnd == host2
	}

	sample1 := sampler.Sample(host2)
	if sample1.Mode != ime.Latin {
		t.Fatalf("first sample on new host: Mode = %v, want %v", sample1.Mode, ime.Latin)
	}
	sample2 := sampler.Sample(host2)
	if sample2.Mode != ime.Latin {
		t.Fatalf("second sample on new host: Mode = %v, want %v", sample2.Mode, ime.Latin)
	}

	if terminalCalls != 1 {
		t.Errorf("isTerminal calls = %d, want 1", terminalCalls)
	}
	if len(checked) != 1 || checked[0] != host2 {
		t.Errorf("checked hosts = %v, want [%v]", checked, host2)
	}
}

func TestWindowSamplerRejectsNonTerminalWithoutCaching(t *testing.T) {
	const (
		validHost   = windows.HWND(0x1001)
		invalidHost = windows.HWND(0x3003)
	)
	current := Focus{
		Foreground: invalidHost,
		Focused:    windows.HWND(0x3004),
		ThreadID:   7,
		Layout:     0x04090409,
	}

	var terminalCalls int
	sampler := NewWindowSampler(validHost)
	sampler.currentFocus = func() (Focus, bool) {
		return current, true
	}
	sampler.isTerminal = func(hwnd windows.HWND) bool {
		terminalCalls++
		return hwnd == validHost
	}

	for tick := 1; tick <= 2; tick++ {
		sample := sampler.Sample(invalidHost)
		if sample.Mode != ime.Unknown {
			t.Fatalf("tick %d: Mode = %v, want %v", tick, sample.Mode, ime.Unknown)
		}
		if sample.Focus == nil || *sample.Focus != current {
			t.Fatalf("tick %d: Focus = %+v, want %+v", tick, sample.Focus, current)
		}
	}
	if terminalCalls != 2 {
		t.Errorf("isTerminal calls for non-terminal = %d, want 2 (must not cache)", terminalCalls)
	}

	// Returning to the previously verified host should still hit the cache.
	current.Foreground = validHost
	sample := sampler.Sample(validHost)
	if sample.Mode != ime.Latin {
		t.Fatalf("return to valid host: Mode = %v, want %v", sample.Mode, ime.Latin)
	}
	if terminalCalls != 2 {
		t.Errorf("isTerminal calls after returning to validHost = %d, want 2", terminalCalls)
	}
}

func TestWindowSamplerUnfocusedTicks(t *testing.T) {
	const (
		host  = windows.HWND(0x1001)
		other = windows.HWND(0x9999)
	)

	t.Run("zero host returns unknown immediately", func(t *testing.T) {
		var focusCalls, terminalCalls int
		sampler := NewWindowSampler(0)
		sampler.currentFocus = func() (Focus, bool) {
			focusCalls++
			return Focus{Foreground: host, Layout: 0x0409}, true
		}
		sampler.isTerminal = func(windows.HWND) bool {
			terminalCalls++
			return true
		}

		sample := sampler.Sample(0)
		if sample.Mode != ime.Unknown || sample.Focus != nil {
			t.Fatalf("Sample(0) = %+v, want Mode=Unknown and Focus=nil", sample)
		}
		if focusCalls != 0 {
			t.Errorf("currentFocus calls = %d, want 0", focusCalls)
		}
		if terminalCalls != 0 {
			t.Errorf("isTerminal calls = %d, want 0", terminalCalls)
		}
	})

	t.Run("foreground mismatch returns unknown without IsTerminal", func(t *testing.T) {
		otherFocus := Focus{
			Foreground: other,
			Focused:    other,
			ThreadID:   11,
			Layout:     0x0409,
		}
		var focusCalls, terminalCalls int
		sampler := NewWindowSampler(0)
		sampler.currentFocus = func() (Focus, bool) {
			focusCalls++
			return otherFocus, true
		}
		sampler.isTerminal = func(windows.HWND) bool {
			terminalCalls++
			return true
		}

		sample := sampler.Sample(host)
		if sample.Mode != ime.Unknown {
			t.Fatalf("Mode = %v, want %v", sample.Mode, ime.Unknown)
		}
		if sample.Focus == nil || *sample.Focus != otherFocus {
			t.Fatalf("Focus = %+v, want %+v", sample.Focus, otherFocus)
		}
		if focusCalls != 1 {
			t.Errorf("currentFocus calls = %d, want 1", focusCalls)
		}
		if terminalCalls != 0 {
			t.Errorf("isTerminal calls = %d, want 0", terminalCalls)
		}
	})

	t.Run("currentFocus failure returns unknown", func(t *testing.T) {
		var terminalCalls int
		sampler := NewWindowSampler(host)
		sampler.currentFocus = func() (Focus, bool) {
			return Focus{}, false
		}
		sampler.isTerminal = func(windows.HWND) bool {
			terminalCalls++
			return true
		}

		sample := sampler.Sample(host)
		if sample.Mode != ime.Unknown || sample.Focus != nil {
			t.Fatalf("Sample = %+v, want Mode=Unknown and Focus=nil", sample)
		}
		if terminalCalls != 0 {
			t.Errorf("isTerminal calls = %d, want 0", terminalCalls)
		}
	})
}

func TestWindowSamplerChineseTOCTOU(t *testing.T) {
	const (
		host   = windows.HWND(0x1001)
		imeWnd = windows.HWND(0x2001)
	)
	initialFocus := Focus{
		Foreground: host,
		Focused:    windows.HWND(0x1002),
		ThreadID:   55,
		Layout:     0x08040804,
	}

	t.Run("skips second CurrentFocus when defaultIMEWnd returns 0", func(t *testing.T) {
		var focusCalls, queryCalls, terminalCalls int
		sampler := NewWindowSampler(host)
		sampler.currentFocus = func() (Focus, bool) {
			focusCalls++
			return initialFocus, true
		}
		sampler.isTerminal = func(windows.HWND) bool {
			terminalCalls++
			return true
		}
		sampler.defaultIMEWnd = func(windows.HWND) windows.HWND {
			return 0
		}
		sampler.queryIME = func(windows.HWND, uintptr) (uintptr, bool) {
			queryCalls++
			return 1, true
		}

		sample := sampler.Sample(host)
		if sample.Mode != ime.Unknown {
			t.Fatalf("Mode = %v, want %v", sample.Mode, ime.Unknown)
		}
		if focusCalls != 1 {
			t.Errorf("currentFocus calls = %d, want 1", focusCalls)
		}
		if queryCalls != 0 {
			t.Errorf("queryIME calls = %d, want 0", queryCalls)
		}
		if terminalCalls != 0 {
			t.Errorf("isTerminal calls = %d, want 0", terminalCalls)
		}
	})

	t.Run("runs second CurrentFocus after SendMessageTimeoutW and classifies when stable", func(t *testing.T) {
		var focusCalls, queryCalls, terminalCalls int
		sampler := NewWindowSampler(host)
		sampler.currentFocus = func() (Focus, bool) {
			focusCalls++
			return initialFocus, true
		}
		sampler.isTerminal = func(windows.HWND) bool {
			terminalCalls++
			return true
		}
		sampler.defaultIMEWnd = func(windows.HWND) windows.HWND {
			return imeWnd
		}
		sampler.queryIME = func(_ windows.HWND, cmd uintptr) (uintptr, bool) {
			queryCalls++
			switch cmd {
			case imcGetOpenStatus:
				return 1, true
			case imcGetConversionMode:
				return 1, true
			default:
				return 0, false
			}
		}

		sample := sampler.Sample(host)
		if sample.Mode != ime.Chinese {
			t.Fatalf("Mode = %v, want %v", sample.Mode, ime.Chinese)
		}
		if focusCalls != 2 {
			t.Errorf("currentFocus calls = %d, want 2", focusCalls)
		}
		if queryCalls != 2 {
			t.Errorf("queryIME calls = %d, want 2", queryCalls)
		}
		if terminalCalls != 0 {
			t.Errorf("isTerminal calls = %d, want 0", terminalCalls)
		}
	})

	t.Run("discards stale reading when focus changes mid-IPC", func(t *testing.T) {
		changedFocus := initialFocus
		changedFocus.Layout = 0x04090409

		var focusCalls, queryCalls int
		sampler := NewWindowSampler(host)
		sampler.currentFocus = func() (Focus, bool) {
			focusCalls++
			if focusCalls == 1 {
				return initialFocus, true
			}
			return changedFocus, true
		}
		sampler.defaultIMEWnd = func(windows.HWND) windows.HWND {
			return imeWnd
		}
		sampler.queryIME = func(_ windows.HWND, cmd uintptr) (uintptr, bool) {
			queryCalls++
			return 1, true
		}

		sample := sampler.Sample(host)
		if sample.Mode != ime.Unknown {
			t.Fatalf("Mode = %v, want %v", sample.Mode, ime.Unknown)
		}
		if focusCalls != 2 {
			t.Errorf("currentFocus calls = %d, want 2", focusCalls)
		}
		if queryCalls != 2 {
			t.Errorf("queryIME calls = %d, want 2", queryCalls)
		}
	})

	t.Run("discards stale reading when second CurrentFocus fails", func(t *testing.T) {
		var focusCalls int
		sampler := NewWindowSampler(host)
		sampler.currentFocus = func() (Focus, bool) {
			focusCalls++
			if focusCalls == 1 {
				return initialFocus, true
			}
			return Focus{}, false
		}
		sampler.defaultIMEWnd = func(windows.HWND) windows.HWND {
			return imeWnd
		}
		sampler.queryIME = func(windows.HWND, uintptr) (uintptr, bool) {
			return 1, true
		}

		sample := sampler.Sample(host)
		if sample.Mode != ime.Unknown {
			t.Fatalf("Mode = %v, want %v", sample.Mode, ime.Unknown)
		}
		if focusCalls != 2 {
			t.Errorf("currentFocus calls = %d, want 2", focusCalls)
		}
	})
}

func BenchmarkWindowSamplerFocusedNonChinese(b *testing.B) {
	const host = windows.HWND(0x1001)
	focus := Focus{
		Foreground: host,
		Focused:    windows.HWND(0x1002),
		ThreadID:   42,
		Layout:     0x04090409,
	}
	sampler := NewWindowSampler(host)
	sampler.currentFocus = func() (Focus, bool) {
		return focus, true
	}
	sampler.isTerminal = func(windows.HWND) bool {
		return true
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if sample := sampler.Sample(host); sample.Mode != ime.Latin {
			b.Fatalf("Mode = %v, want %v", sample.Mode, ime.Latin)
		}
	}
}

func BenchmarkWindowSamplerFocusedChinese(b *testing.B) {
	const (
		host   = windows.HWND(0x1001)
		imeWnd = windows.HWND(0x2001)
	)
	focus := Focus{
		Foreground: host,
		Focused:    windows.HWND(0x1002),
		ThreadID:   55,
		Layout:     0x08040804,
	}
	sampler := NewWindowSampler(host)
	sampler.currentFocus = func() (Focus, bool) {
		return focus, true
	}
	sampler.isTerminal = func(windows.HWND) bool {
		return true
	}
	sampler.defaultIMEWnd = func(windows.HWND) windows.HWND {
		return imeWnd
	}
	sampler.queryIME = func(windows.HWND, uintptr) (uintptr, bool) {
		return 1, true
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if sample := sampler.Sample(host); sample.Mode != ime.Chinese {
			b.Fatalf("Mode = %v, want %v", sample.Mode, ime.Chinese)
		}
	}
}
