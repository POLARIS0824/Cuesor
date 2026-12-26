package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// bindThemes registers a reactive effect that keeps the window's Light and Dark
// themes synced with OS accessibility preferences (HighContrast and TextScale)
// while preserving Cuesor's WCAG-verified palette tokens.
func bindThemes() {
	ctx := ui.Current()
	ui.Effect(func() {
		light, dark := buildThemes(ctx.Preferences())
		ctx.SetThemes(light, dark)
	})
}

// buildThemes returns WCAG 2.2 AA Light and Dark themes (or AAA-level High
// Contrast palettes when prefs.HighContrast is true) with prefs.TextScale
// applied. Untrusted OS accent colors in prefs.Accent are intentionally
// ignored so primary buttons and status indicators keep verified contrast.
func buildThemes(prefs ui.Preferences) (light, dark *ui.Theme) {
	return lightTheme(prefs), darkTheme(prefs)
}

func lightTheme(prefs ui.Preferences) *ui.Theme {
	t := ui.LightTheme()
	t.TextMuted = s.Hex("#52525b")
	t.Border = s.Hex("#868690")
	t.Success = s.Hex("#15803d")
	t.Warning = s.Hex("#b45309")
	t.Focus = s.Hex("#2563eb")

	if prefs.HighContrast {
		t.Text = s.Hex("#09090b")
		t.TextMuted = s.Hex("#3f3f46")
		t.Border = s.Hex("#3f3f46")
		t.Accent = s.Hex("#1e40af")
		t.AccentHover = s.Hex("#1e3a8a")
		t.AccentPressed = s.Hex("#172554")
		t.AccentText = s.Hex("#ffffff")
		t.Danger = s.Hex("#991b1b")
		t.Warning = s.Hex("#92400e")
		t.Success = s.Hex("#166534")
		t.Focus = s.Hex("#1d4ed8")
	}

	applyTextScale(t, prefs.TextScale)
	return t
}

func darkTheme(prefs ui.Preferences) *ui.Theme {
	t := ui.DarkTheme()
	t.Accent = s.Hex("#60a5fa")
	t.AccentHover = s.Hex("#93c5fd")
	t.AccentPressed = s.Hex("#3b82f6")
	t.AccentText = s.Hex("#18181b")
	t.Border = s.Hex("#787882")
	t.Focus = s.Hex("#60a5fa")

	if prefs.HighContrast {
		t.Background = s.Hex("#09090b")
		t.Surface = s.Hex("#18181b")
		t.Text = s.Hex("#ffffff")
		t.TextMuted = s.Hex("#d4d4d8")
		t.Border = s.Hex("#a1a1aa")
		t.Accent = s.Hex("#93c5fd")
		t.AccentHover = s.Hex("#bfdbfe")
		t.AccentPressed = s.Hex("#60a5fa")
		t.AccentText = s.Hex("#09090b")
		t.Danger = s.Hex("#fca5a5")
		t.Warning = s.Hex("#fcd34d")
		t.Success = s.Hex("#86efac")
		t.Focus = s.Hex("#93c5fd")
	}

	applyTextScale(t, prefs.TextScale)
	return t
}

func applyTextScale(t *ui.Theme, scale float32) {
	if scale > 0 && scale != 1 {
		t.FontSize *= scale
	}
}
