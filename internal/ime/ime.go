// Package ime holds the cursor-color model: IME mode classification, color
// parsing, the terminal sequences that paint the cursor, and the state that
// keeps writes idempotent.
package ime

import (
	"fmt"
	"strconv"
	"strings"
)

// Mode is the input state of the focused window that the cursor color shows.
type Mode uint8

const (
	Unknown Mode = iota
	Chinese
	Latin
)

func (m Mode) String() string {
	switch m {
	case Chinese:
		return "chinese"
	case Latin:
		return "latin"
	default:
		return "unknown"
	}
}

// Classify maps a keyboard layout and the IME conversion state to a mode.
// A query failure is never evidence of Latin mode.
func Classify(language uint16, open, conversion *uintptr) Mode {
	if language&0x03FF == 0x09 {
		return Latin
	}
	if language == 0x0804 {
		if open == nil {
			return Unknown
		}
		if *open == 0 {
			return Latin
		}
		if conversion == nil {
			return Unknown
		}
		if *conversion&1 != 0 {
			return Chinese
		}
		return Latin
	}
	return Unknown
}

// Color is an RGB cursor color packed as 0xRRGGBB.
type Color uint32

// ParseColor parses #RRGGBB, rejecting anything that could carry terminal
// control sequences.
func ParseColor(value string) (Color, error) {
	hex := strings.TrimPrefix(value, "#")
	if len(hex) != 6 {
		return 0, fmt.Errorf("invalid color %q; expected #RRGGBB", value)
	}
	for i := 0; i < len(hex); i++ {
		c := hex[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return 0, fmt.Errorf("invalid color %q; expected #RRGGBB", value)
		}
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid color %q; expected #RRGGBB", value)
	}
	return Color(v), nil
}

// Sequence returns the OSC 12 sequence that sets the cursor color.
func (c Color) Sequence() string {
	return fmt.Sprintf("\x1b]12;#%06X\x1b\\", uint32(c))
}

// ResetCursor restores the terminal theme's cursor color.
const ResetCursor = "\x1b]112\x1b\\"

// Colors are the cursor colors of Chinese and Latin input.
type Colors struct {
	Chinese Color
	Latin   Color
}

// Sequence returns the sequence for mode; Unknown restores the theme color.
func (c Colors) Sequence(mode Mode) string {
	switch mode {
	case Chinese:
		return c.Chinese.Sequence()
	case Latin:
		return c.Latin.Sequence()
	default:
		return ResetCursor
	}
}

// ColorState remembers the last color committed to a console host. Only commit
// a transition after the native output call succeeds.
type ColorState struct {
	has  bool
	mode Mode
	host uintptr
}

// Pending reports whether mode on host differs from what was applied. The
// initial Unknown state is never written.
func (s *ColorState) Pending(mode Mode, host uintptr) (Mode, bool) {
	if s.has && s.mode == mode && s.host == host {
		return Unknown, false
	}
	if !s.has && mode == Unknown {
		return Unknown, false
	}
	return mode, true
}

// Applied records a successful write.
func (s *ColorState) Applied(mode Mode, host uintptr) {
	s.has = true
	s.mode = mode
	s.host = host
}

// IsColored reports whether the last applied mode painted the cursor.
func (s *ColorState) IsColored() bool {
	return s.has && s.mode != Unknown
}
