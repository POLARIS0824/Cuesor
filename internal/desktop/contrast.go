package desktop

import (
	"math"

	s "github.com/egoist/mygo/style"
)

const (
	contrastLuminanceThreshold = 0.179
	minNonTextContrastRatio    = 3.0
)

var (
	contrastDark  = s.Hex("#18181b")
	contrastLight = s.Hex("#ffffff")

	// Outer frame border tokens maintain >= 3.0:1 contrast against both MyGo's
	// Light surface (#f4f4f5) and Dark surface (#27272a). Defined once as a
	// package variable to stay within MyGo's s.LightDark pair budget.
	swatchOuterBorderLight = s.Hex("#52525b")
	swatchOuterBorderDark  = s.Hex("#a1a1aa")
	swatchOuterBorderColor = s.LightDark(swatchOuterBorderLight, swatchOuterBorderDark)
)

// colorRelativeLuminance returns the WCAG 2.2 relative luminance of c in [0, 1].
func colorRelativeLuminance(c s.Color) float64 {
	srgb := c.SRGB()
	return 0.2126*linearizeChannel(srgb.R) +
		0.7152*linearizeChannel(srgb.G) +
		0.0722*linearizeChannel(srgb.B)
}

func linearizeChannel(channel uint8) float64 {
	v := float64(channel) / 255.0
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

// colorContrastRatio returns the WCAG 2.2 contrast ratio between two colors in [1, 21].
func colorContrastRatio(a, b s.Color) float64 {
	la := colorRelativeLuminance(a)
	lb := colorRelativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// contrastingBoundary picks a high-contrast boundary/backdrop color for c per
// WCAG 2.2 SC 1.4.11: #18181b when luminance >= 0.179, and #ffffff otherwise.
func contrastingBoundary(c s.Color) s.Color {
	if colorRelativeLuminance(c) >= contrastLuminanceThreshold {
		return contrastDark
	}
	return contrastLight
}
