//go:build windows

package winapi

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"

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

func TestIdentityCachesSuccessfulLookup(t *testing.T) {
	orig := processIdentity
	t.Cleanup(func() {
		processIdentity = orig
	})

	var calls atomic.Int32
	processIdentity = &identityCache{
		resolver: func() (string, error) {
			calls.Add(1)
			return "S-1-5-21-100-S-1-16-8192-", nil
		},
	}

	const goroutines = 8
	var wg sync.WaitGroup
	results := make([]string, goroutines)
	errs := make([]error, goroutines)
	for i := range goroutines {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = Identity()
		}(i)
	}
	wg.Wait()

	for i := range goroutines {
		if errs[i] != nil {
			t.Fatalf("goroutine %d: Identity() error = %v", i, errs[i])
		}
		if results[i] != "S-1-5-21-100-S-1-16-8192-" {
			t.Fatalf("goroutine %d: Identity() = %q, want %q", i, results[i], "S-1-5-21-100-S-1-16-8192-")
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("resolver calls = %d, want 1", got)
	}
}

func TestIdentityRetriesAfterTransientError(t *testing.T) {
	orig := processIdentity
	t.Cleanup(func() {
		processIdentity = orig
	})

	transientErr := errors.New("temporary token failure")
	var calls int
	processIdentity = &identityCache{
		resolver: func() (string, error) {
			calls++
			if calls <= 2 {
				return "", transientErr
			}
			return "S-1-5-21-200-S-1-16-12288-", nil
		},
	}

	for attempt := 1; attempt <= 2; attempt++ {
		got, err := Identity()
		if !errors.Is(err, transientErr) {
			t.Fatalf("attempt %d: err = %v, want %v", attempt, err, transientErr)
		}
		if got != "" {
			t.Fatalf("attempt %d: identity = %q, want empty", attempt, got)
		}
	}
	if calls != 2 {
		t.Fatalf("resolver calls after failures = %d, want 2", calls)
	}

	got, err := Identity()
	if err != nil {
		t.Fatalf("third attempt: unexpected error = %v", err)
	}
	if got != "S-1-5-21-200-S-1-16-12288-" {
		t.Fatalf("third attempt: identity = %q, want %q", got, "S-1-5-21-200-S-1-16-12288-")
	}
	if calls != 3 {
		t.Fatalf("resolver calls after success = %d, want 3", calls)
	}

	// Subsequent calls must return the cached identity without invoking resolver.
	got2, err := Identity()
	if err != nil {
		t.Fatalf("cached attempt: unexpected error = %v", err)
	}
	if got2 != got {
		t.Fatalf("cached attempt: identity = %q, want %q", got2, got)
	}
	if calls != 3 {
		t.Fatalf("resolver calls after cached read = %d, want 3", calls)
	}
}

func BenchmarkIdentity(b *testing.B) {
	b.Run("uncached_query", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			if _, err := queryIdentity(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("cached", func(b *testing.B) {
		if _, err := Identity(); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			if _, err := Identity(); err != nil {
				b.Fatal(err)
			}
		}
	})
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

func TestBuildKernelObjectSDDL(t *testing.T) {
	elevatedSDDL, err := buildKernelObjectSDDL("S-1-5-21-1-2-3-1001", "S-1-16-12288", true)
	if err != nil {
		t.Fatalf("elevated buildKernelObjectSDDL error: %v", err)
	}
	wantElevated := "D:P(A;;GA;;;BA)(A;;GA;;;SY)S:(ML;;NW;;;S-1-16-12288)"
	if elevatedSDDL != wantElevated {
		t.Errorf("elevated SDDL = %q, want %q", elevatedSDDL, wantElevated)
	}
	if _, err := windows.SecurityDescriptorFromString(elevatedSDDL); err != nil {
		t.Errorf("elevated SDDL rejected by Windows: %v", err)
	}

	userSDDL, err := buildKernelObjectSDDL("S-1-5-21-1-2-3-1001", "S-1-16-8192", false)
	if err != nil {
		t.Fatalf("non-elevated buildKernelObjectSDDL error: %v", err)
	}
	wantUser := "D:P(A;;GA;;;S-1-5-21-1-2-3-1001)S:(ML;;NW;;;S-1-16-8192)"
	if userSDDL != wantUser {
		t.Errorf("non-elevated SDDL = %q, want %q", userSDDL, wantUser)
	}
	if _, err := windows.SecurityDescriptorFromString(userSDDL); err != nil {
		t.Errorf("non-elevated SDDL rejected by Windows: %v", err)
	}

	if _, err := buildKernelObjectSDDL("", "S-1-16-8192", false); err == nil {
		t.Error("expected error when non-elevated userSID is empty")
	}
}

func TestVerifySecurityMatch(t *testing.T) {
	if err := verifySecurityMatch("S-1-5-32-544", "S-1-16-12288", "S-1-5-32-544", "S-1-16-12288"); err != nil {
		t.Errorf("exact match failed: %v", err)
	}
	if err := verifySecurityMatch("S-1-5-21-1-2-3-1001", "S-1-16-12288", "S-1-5-32-544", "S-1-16-12288"); err == nil {
		t.Error("owner mismatch succeeded, want error")
	}
	if err := verifySecurityMatch("S-1-5-32-544", "S-1-16-8192", "S-1-5-32-544", "S-1-16-12288"); err == nil {
		t.Error("integrity mismatch succeeded, want error")
	}
	if err := verifySecurityMatch("S-1-5-32-544", "", "S-1-5-32-544", "S-1-16-12288"); err == nil {
		t.Error("missing integrity label succeeded, want error")
	}
}

func TestKernelObjectSecurityAttributesAndVerify(t *testing.T) {
	sec, err := currentProcessSecurity()
	if err != nil {
		t.Fatalf("currentProcessSecurity: %v", err)
	}
	sa, err := KernelObjectSecurityAttributes()
	if err != nil {
		t.Fatalf("KernelObjectSecurityAttributes: %v", err)
	}
	if sa == nil || sa.SecurityDescriptor == nil || !sa.SecurityDescriptor.IsValid() {
		t.Fatalf("invalid SecurityAttributes: %+v", sa)
	}
	if sa.Length != uint32(unsafe.Sizeof(windows.SecurityAttributes{})) {
		t.Errorf("SecurityAttributes.Length = %d, want %d", sa.Length, unsafe.Sizeof(windows.SecurityAttributes{}))
	}
	if label, ok := extractMandatoryLabelSID(sa.SecurityDescriptor); !ok || label != sec.IntegritySID {
		t.Errorf("extractMandatoryLabelSID = (%q, %v), want (%q, true)", label, ok, sec.IntegritySID)
	}

	prefix := KernelObjectNamespacePrefix()
	if !strings.HasSuffix(prefix, `\`) {
		t.Fatalf("KernelObjectNamespacePrefix = %q, want trailing backslash", prefix)
	}

	// Trusted event created with explicit SecurityAttributes must pass verification.
	trustedName := fmt.Sprintf(`%sCuesor-test-trusted-%d`, prefix, os.Getpid())
	trusted, err := CreateExclusiveEvent(sa, 1, 0, trustedName)
	if err != nil {
		t.Fatalf("CreateExclusiveEvent(trusted): %v", err)
	}
	defer closeHandle(trusted)

	if err := VerifyKernelObjectSecurity(trusted); err != nil {
		t.Errorf("VerifyKernelObjectSecurity(trusted) = %v, want nil", err)
	}
	opened, err := windows.OpenEvent(windows.SYNCHRONIZE|windows.READ_CONTROL, false, utf16Ptr(trustedName))
	if err != nil {
		t.Fatalf("OpenEvent(trusted): %v", err)
	}
	defer closeHandle(opened)
	if err := VerifyKernelObjectSecurity(opened); err != nil {
		t.Errorf("VerifyKernelObjectSecurity(opened trusted) = %v, want nil", err)
	}

	// Event created with nil security attributes lacks our mandatory label and must be rejected.
	untrustedName := fmt.Sprintf(`Local\Cuesor-test-untrusted-%d`, os.Getpid())
	untrusted, err := windows.CreateEvent(nil, 1, 0, utf16Ptr(untrustedName))
	if err != nil {
		t.Fatalf("CreateEvent(untrusted): %v", err)
	}
	defer closeHandle(untrusted)
	if err := VerifyKernelObjectSecurity(untrusted); err == nil {
		t.Error("VerifyKernelObjectSecurity(nil SA event) = nil, want error")
	}

	// Event created with a lower integrity label (Low, S-1-16-4096) must be rejected.
	if sec.IntegritySID != "" && sec.IntegritySID != "S-1-16-4096" {
		lowSDDL, err := buildKernelObjectSDDL(sec.UserSID, "S-1-16-4096", sec.Elevated)
		if err != nil {
			t.Fatalf("buildKernelObjectSDDL(low): %v", err)
		}
		lowSD, err := windows.SecurityDescriptorFromString(lowSDDL)
		if err != nil {
			t.Fatalf("SecurityDescriptorFromString(low): %v", err)
		}
		lowSA := &windows.SecurityAttributes{
			Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
			SecurityDescriptor: lowSD,
		}
		lowName := fmt.Sprintf(`Local\Cuesor-test-low-%d`, os.Getpid())
		lowEvent, err := CreateExclusiveEvent(lowSA, 1, 0, lowName)
		if err != nil {
			t.Fatalf("CreateExclusiveEvent(low): %v", err)
		}
		defer closeHandle(lowEvent)
		if err := VerifyKernelObjectSecurity(lowEvent); err == nil {
			t.Error("VerifyKernelObjectSecurity(low integrity event) = nil, want error")
		}
	}
}

func TestCreateExclusiveClosesHandleOnAlreadyExists(t *testing.T) {
	sa, err := KernelObjectSecurityAttributes()
	if err != nil {
		t.Fatalf("KernelObjectSecurityAttributes: %v", err)
	}
	prefix := KernelObjectNamespacePrefix()

	t.Run("event", func(t *testing.T) {
		name := fmt.Sprintf(`%sCuesor-test-dup-event-%d`, prefix, os.Getpid())
		first, err := CreateExclusiveEvent(sa, 1, 0, name)
		if err != nil {
			t.Fatalf("first CreateExclusiveEvent: %v", err)
		}
		dup, err := CreateExclusiveEvent(sa, 1, 0, name)
		if !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			closeHandle(first)
			closeHandle(dup)
			t.Fatalf("second CreateExclusiveEvent err = %v, want ERROR_ALREADY_EXISTS", err)
		}
		if dup != 0 {
			closeHandle(first)
			closeHandle(dup)
			t.Fatalf("second CreateExclusiveEvent returned non-zero handle %v", dup)
		}
		// Closing first must destroy the kernel object, proving dup was closed.
		closeHandle(first)
		recreated, err := CreateExclusiveEvent(sa, 1, 0, name)
		if err != nil {
			t.Fatalf("recreated CreateExclusiveEvent err = %v, want nil (duplicate handle leaked?)", err)
		}
		closeHandle(recreated)
	})

	t.Run("mutex", func(t *testing.T) {
		name := fmt.Sprintf(`%sCuesor-test-dup-mutex-%d`, prefix, os.Getpid())
		first, err := CreateExclusiveMutex(sa, false, name)
		if err != nil {
			t.Fatalf("first CreateExclusiveMutex: %v", err)
		}
		dup, err := CreateExclusiveMutex(sa, false, name)
		if !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			closeHandle(first)
			closeHandle(dup)
			t.Fatalf("second CreateExclusiveMutex err = %v, want ERROR_ALREADY_EXISTS", err)
		}
		if dup != 0 {
			closeHandle(first)
			closeHandle(dup)
			t.Fatalf("second CreateExclusiveMutex returned non-zero handle %v", dup)
		}
		// Closing first must destroy the kernel object, proving dup was closed.
		closeHandle(first)
		recreated, err := CreateExclusiveMutex(sa, false, name)
		if err != nil {
			t.Fatalf("recreated CreateExclusiveMutex err = %v, want nil (duplicate handle leaked?)", err)
		}
		closeHandle(recreated)
	})
}
