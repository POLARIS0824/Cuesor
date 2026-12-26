package desktop

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type contrastPair struct {
	name string
	fg   s.Color
	bg   s.Color
	min  float64
}

func srgbLinear(channel uint8) float64 {
	c := float64(channel) / 255.0
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func relativeLuminance(c s.Color) float64 {
	return 0.2126*srgbLinear(c.R) + 0.7152*srgbLinear(c.G) + 0.0722*srgbLinear(c.B)
}

func contrastRatio(fg, bg s.Color) float64 {
	if fg.A < 255 {
		fg = fg.Over(bg)
	}
	l1 := relativeLuminance(fg)
	l2 := relativeLuminance(bg)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

// themeUIPairs returns the 14 core UI color pairs audited for each theme
// (28 pairs across Light and Dark) plus AccentHover and AccentPressed button states.
func themeUIPairs(t *ui.Theme, textMin, nonTextMin float64) []contrastPair {
	return []contrastPair{
		// Normal text pairs (WCAG 2.2 SC 1.4.3 >= 4.5:1 AA; SC 1.4.6 >= 7.0:1 AAA)
		{name: "Text on Background", fg: t.Text, bg: t.Background, min: textMin},
		{name: "Text on Surface", fg: t.Text, bg: t.Surface, min: textMin},
		{name: "TextMuted on Background", fg: t.TextMuted, bg: t.Background, min: textMin},
		{name: "TextMuted on Surface", fg: t.TextMuted, bg: t.Surface, min: textMin},
		{name: "AccentText on Accent", fg: t.AccentText, bg: t.Accent, min: textMin},
		{name: "Danger on Background", fg: t.Danger, bg: t.Background, min: textMin},

		// Non-text UI components and states (WCAG 2.2 SC 1.4.11 >= 3.0:1)
		{name: "Border on Background", fg: t.Border, bg: t.Background, min: nonTextMin},
		{name: "Border on Surface", fg: t.Border, bg: t.Surface, min: nonTextMin},
		{name: "Focus on Background", fg: t.Focus, bg: t.Background, min: nonTextMin},
		{name: "Focus on Surface", fg: t.Focus, bg: t.Surface, min: nonTextMin},
		{name: "Danger on Surface", fg: t.Danger, bg: t.Surface, min: nonTextMin},
		{name: "Warning on Surface", fg: t.Warning, bg: t.Surface, min: nonTextMin},
		{name: "Success on Surface", fg: t.Success, bg: t.Surface, min: nonTextMin},
		{name: "Accent on Surface", fg: t.Accent, bg: t.Surface, min: nonTextMin},

		// Interactive primary button hover/pressed text states
		{name: "AccentText on AccentHover", fg: t.AccentText, bg: t.AccentHover, min: textMin},
		{name: "AccentText on AccentPressed", fg: t.AccentText, bg: t.AccentPressed, min: textMin},
	}
}

func assertThemeContrast(t *testing.T, label string, theme *ui.Theme, textMin, nonTextMin float64) {
	t.Helper()
	if theme.Focus.A != 255 {
		t.Errorf("%s: Focus color alpha = %d, want 255 (opaque)", label, theme.Focus.A)
	}
	for _, pair := range themeUIPairs(theme, textMin, nonTextMin) {
		ratio := contrastRatio(pair.fg, pair.bg)
		if ratio < pair.min {
			t.Errorf("%s %s: contrast %.2f:1 < %.1f:1 (fg=#%02x%02x%02x/%d bg=#%02x%02x%02x/%d)",
				label, pair.name, ratio, pair.min,
				pair.fg.R, pair.fg.G, pair.fg.B, pair.fg.A,
				pair.bg.R, pair.bg.G, pair.bg.B, pair.bg.A,
			)
		}
	}
}

func TestThemeContrastWCAGAA(t *testing.T) {
	light, dark := buildThemes(ui.Preferences{TextScale: 1})
	assertThemeContrast(t, "Light AA", light, 4.5, 3.0)
	assertThemeContrast(t, "Dark AA", dark, 4.5, 3.0)
}

func TestThemeContrastHighContrastAAA(t *testing.T) {
	light, dark := buildThemes(ui.Preferences{HighContrast: true, TextScale: 1})
	assertThemeContrast(t, "High Contrast Light", light, 7.0, 3.0)
	assertThemeContrast(t, "High Contrast Dark", dark, 7.0, 3.0)
}

func TestBuildThemesTextScaleAndAccent(t *testing.T) {
	baseSize := ui.LightTheme().FontSize
	lightBase, darkBase := buildThemes(ui.Preferences{TextScale: 1})

	for _, tc := range []struct {
		name      string
		scale     float32
		wantScale float32
	}{
		{name: "zero keeps default", scale: 0, wantScale: 1},
		{name: "negative keeps default", scale: -0.5, wantScale: 1},
		{name: "unit keeps default", scale: 1, wantScale: 1},
		{name: "1.25x", scale: 1.25, wantScale: 1.25},
		{name: "1.5x", scale: 1.5, wantScale: 1.5},
		{name: "2.0x", scale: 2.0, wantScale: 2.0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			light, dark := buildThemes(ui.Preferences{
				TextScale: tc.scale,
				Accent:    s.Hex("#facc15"),
			})
			wantSize := baseSize * tc.wantScale
			if light.FontSize != wantSize {
				t.Errorf("light FontSize = %v, want %v", light.FontSize, wantSize)
			}
			if dark.FontSize != wantSize {
				t.Errorf("dark FontSize = %v, want %v", dark.FontSize, wantSize)
			}
			if light.Accent != lightBase.Accent || light.AccentText != lightBase.AccentText {
				t.Errorf("light accent overridden by OS preference: got %v / %v", light.Accent, light.AccentText)
			}
			if dark.Accent != darkBase.Accent || dark.AccentText != darkBase.AccentText {
				t.Errorf("dark accent overridden by OS preference: got %v / %v", dark.Accent, dark.AccentText)
			}
		})
	}
}

func TestThemeTesterDarkAndPreferences(t *testing.T) {
	var ctx *ui.Context
	tt := ui.NewTester(func() {
		ctx = ui.Current()
		bindThemes()
	}, 400, 300)
	defer tt.Close()

	baseFontSize := ui.LightTheme().FontSize
	lightAA, darkAA := buildThemes(ui.Preferences{TextScale: 1})
	lightHC, darkHC := buildThemes(ui.Preferences{HighContrast: true, TextScale: 1})

	// Initial Light AA theme.
	if got := ctx.Theme(); got.Dark {
		t.Fatalf("initial theme Dark = true, want false")
	} else if got.TextMuted != lightAA.TextMuted || got.Border != lightAA.Border || got.Focus != lightAA.Focus || got.Warning != lightAA.Warning || got.Success != lightAA.Success {
		t.Errorf("initial Light AA tokens mismatch: got TextMuted=%v Border=%v Focus=%v Warning=%v Success=%v",
			got.TextMuted, got.Border, got.Focus, got.Warning, got.Success)
	}

	// Toggle Dark -> Light -> Dark via SetDark.
	tt.SetDark(true)
	if got := ctx.Theme(); !got.Dark {
		t.Fatalf("after SetDark(true): Dark = false, want true")
	} else if got.Accent != darkAA.Accent || got.AccentText != darkAA.AccentText || got.Border != darkAA.Border || got.Focus != darkAA.Focus {
		t.Errorf("Dark AA tokens mismatch: got Accent=%v AccentText=%v Border=%v Focus=%v",
			got.Accent, got.AccentText, got.Border, got.Focus)
	}

	tt.SetDark(false)
	if got := ctx.Theme(); got.Dark || got.TextMuted != lightAA.TextMuted {
		t.Errorf("after SetDark(false): Dark=%v TextMuted=%v, want false / %v", got.Dark, got.TextMuted, lightAA.TextMuted)
	}

	// Enable HighContrast + TextScale 1.5 + untrusted OS Accent (must be ignored).
	tt.SetPreferences(ui.Preferences{
		HighContrast: true,
		TextScale:    1.5,
		Accent:       s.Hex("#facc15"),
	})
	if got := ctx.Theme(); got.Dark {
		t.Fatalf("HighContrast Light: Dark = true, want false")
	} else {
		assertThemeContrast(t, "Tester High Contrast Light", got, 7.0, 3.0)
		if got.Text != lightHC.Text || got.TextMuted != lightHC.TextMuted || got.Accent != lightHC.Accent || got.AccentText != lightHC.AccentText || got.Focus != lightHC.Focus {
			t.Errorf("HighContrast Light tokens mismatch: got Text=%v TextMuted=%v Accent=%v AccentText=%v Focus=%v",
				got.Text, got.TextMuted, got.Accent, got.AccentText, got.Focus)
		}
		if wantSize := baseFontSize * 1.5; got.FontSize != wantSize {
			t.Errorf("HighContrast Light FontSize = %v, want %v", got.FontSize, wantSize)
		}
	}

	// Switch to Dark while HighContrast + TextScale 1.5 are active.
	tt.SetDark(true)
	if got := ctx.Theme(); !got.Dark {
		t.Fatalf("HighContrast Dark: Dark = false, want true")
	} else {
		assertThemeContrast(t, "Tester High Contrast Dark", got, 7.0, 3.0)
		if got.Background != darkHC.Background || got.Surface != darkHC.Surface || got.Text != darkHC.Text || got.Accent != darkHC.Accent || got.AccentText != darkHC.AccentText || got.Focus != darkHC.Focus {
			t.Errorf("HighContrast Dark tokens mismatch: got Background=%v Surface=%v Text=%v Accent=%v AccentText=%v Focus=%v",
				got.Background, got.Surface, got.Text, got.Accent, got.AccentText, got.Focus)
		}
		if wantSize := baseFontSize * 1.5; got.FontSize != wantSize {
			t.Errorf("HighContrast Dark FontSize = %v, want %v", got.FontSize, wantSize)
		}
	}

	// Reset preferences back to standard AA and 1.0 text scale.
	tt.SetPreferences(ui.Preferences{TextScale: 1})
	if got := ctx.Theme(); !got.Dark || got.Accent != darkAA.Accent || got.FontSize != baseFontSize {
		t.Errorf("after resetting preferences: Dark=%v Accent=%v FontSize=%v, want true / %v / %v",
			got.Dark, got.Accent, got.FontSize, darkAA.Accent, baseFontSize)
	}

	if untracked := tt.Untracked(); len(untracked) > 0 {
		t.Errorf("untracked signal reads: %v", untracked)
	}
}
