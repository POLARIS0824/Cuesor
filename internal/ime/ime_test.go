package ime

import "testing"

func ptr(v uintptr) *uintptr { return &v }

func TestFailedOrUnsupportedQueriesStayUnknown(t *testing.T) {
	cases := []struct {
		language         uint16
		open, conversion *uintptr
	}{
		{0x0804, nil, nil},
		{0x0804, ptr(1), nil},
		{0x0411, ptr(1), ptr(1)},
		{0, ptr(0), nil},
	}
	for _, tc := range cases {
		if got := Classify(tc.language, tc.open, tc.conversion); got != Unknown {
			t.Errorf("Classify(%#x, %v, %v) = %v, want unknown", tc.language, tc.open, tc.conversion, got)
		}
	}
}

func TestDistinguishesLayoutAndConversionModes(t *testing.T) {
	cases := []struct {
		language         uint16
		open, conversion *uintptr
		want             Mode
	}{
		{0x0409, nil, nil, Latin},
		{0x0809, nil, nil, Latin}, // UK English
		{0x0804, ptr(0), nil, Latin},
		{0x0804, ptr(1), ptr(1), Chinese},
		{0x0804, ptr(1), ptr(0x400), Latin},
	}
	for _, tc := range cases {
		if got := Classify(tc.language, tc.open, tc.conversion); got != tc.want {
			t.Errorf("Classify(%#x, %v, %v) = %v, want %v", tc.language, tc.open, tc.conversion, got, tc.want)
		}
	}
}

func TestColorInputCannotInjectTerminalControlSequences(t *testing.T) {
	for _, invalid := range []string{"#fff", "#12345678", "#GG0000", "#123456\x07", "#你好"} {
		if _, err := ParseColor(invalid); err == nil {
			t.Errorf("ParseColor(%q) succeeded, want error", invalid)
		}
	}
	color, err := ParseColor("#ff7800")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := color.Sequence(), "\x1b]12;#FF7800\x1b\\"; got != want {
		t.Errorf("sequence = %q, want %q", got, want)
	}
	colors := Colors{Chinese: Color(0xFF7800), Latin: Color(0x0077FF)}
	if got := colors.Sequence(Unknown); got != ResetCursor {
		t.Errorf("unknown sequence = %q, want reset", got)
	}
}

func TestFocusLossRestoresOnceAndFailedWritesRemainPending(t *testing.T) {
	var state ColorState
	if _, ok := state.Pending(Unknown, 1); ok {
		t.Fatal("initial unknown should not be pending")
	}
	if m, ok := state.Pending(Chinese, 1); !ok || m != Chinese {
		t.Fatalf("pending chinese = (%v, %v), want (chinese, true)", m, ok)
	}
	if _, ok := state.Pending(Chinese, 1); !ok {
		t.Fatal("unapplied chinese write should still be pending")
	}
	state.Applied(Chinese, 1)
	if !state.IsColored() {
		t.Fatal("state should be colored")
	}
	if _, ok := state.Pending(Chinese, 1); ok {
		t.Fatal("applied chinese should not be pending")
	}
	if m, ok := state.Pending(Chinese, 2); !ok || m != Chinese {
		t.Fatalf("pending on new host = (%v, %v), want (chinese, true)", m, ok)
	}
	if m, ok := state.Pending(Unknown, 1); !ok || m != Unknown {
		t.Fatalf("pending reset = (%v, %v), want (unknown, true)", m, ok)
	}
	state.Applied(Unknown, 1)
	if state.IsColored() {
		t.Fatal("state should not be colored")
	}
	if _, ok := state.Pending(Unknown, 1); ok {
		t.Fatal("applied reset should not be pending")
	}
	if m, ok := state.Pending(Chinese, 1); !ok || m != Chinese {
		t.Fatalf("pending after reset = (%v, %v), want (chinese, true)", m, ok)
	}
}
