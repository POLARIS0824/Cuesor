//go:build windows

package winapi

import (
	"os"
	"strings"
	"testing"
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

