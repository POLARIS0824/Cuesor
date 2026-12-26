package desktop

import (
	"testing"

	s "github.com/egoist/mygo/style"
)

func TestContrastingBoundaryExtremeAndThresholdColors(t *testing.T) {
	cases := []struct {
		hex      string
		wantDark bool
	}{
		// All 12 factory scheme colors
		{"#F76B15", true},  // Classic Chinese
		{"#0090FF", true},  // Classic English
		{"#E54D2E", true},  // Coral Chinese
		{"#12A594", true},  // Coral English
		{"#6E56CF", false}, // Dusk Chinese
		{"#FFC53D", true},  // Dusk English
		{"#30A46C", true},  // Aurora Chinese
		{"#00A2C7", true},  // Aurora English
		{"#D6409F", true},  // Rose Chinese (L=0.2047 >= 0.179)
		{"#86EAD4", true},  // Rose English
		{"#A18072", true},  // Sand Chinese
		{"#3E63DD", false}, // Sand English

		// Extreme and threshold custom colors
		{"#000000", false},
		{"#ffffff", true},
		{"#808080", true}, // luminance ~0.216 >= 0.179
		{"#F8FAFC", true},
		{"#1E1B4B", false},
		{"#747474", false}, // luminance ~0.175 < 0.179
		{"#767676", true},  // luminance ~0.181 >= 0.179
	}

	for _, tc := range cases {
		c := s.Hex(tc.hex)
		boundary := contrastingBoundary(c)
		want := contrastLight
		if tc.wantDark {
			want = contrastDark
		}
		if boundary != want {
			t.Errorf("contrastingBoundary(%s) (L=%.4f) = %+v, want %+v",
				tc.hex, colorRelativeLuminance(c), boundary, want)
		}
		if ratio := colorContrastRatio(c, boundary); ratio < minNonTextContrastRatio {
			t.Errorf("color %s: contrast against boundary = %.2f:1, want >= %.1f:1",
				tc.hex, ratio, minNonTextContrastRatio)
		}
	}
}

func TestOuterFrameContrastAgainstLightAndDarkSurfaces(t *testing.T) {
	light, dark, ok := swatchOuterBorderColor.Pair()
	if !ok {
		t.Fatal("swatchOuterBorderColor must be a LightDark pair")
	}
	if light != swatchOuterBorderLight || dark != swatchOuterBorderDark {
		t.Fatalf("swatchOuterBorderColor.Pair() = (%+v, %+v), want (%+v, %+v)",
			light, dark, swatchOuterBorderLight, swatchOuterBorderDark)
	}

	lightSurfaces := []struct {
		name string
		hex  string
	}{
		{"light surface", "#f4f4f5"},
		{"light background", "#ffffff"},
	}
	for _, surface := range lightSurfaces {
		ratio := colorContrastRatio(light, s.Hex(surface.hex))
		if ratio < minNonTextContrastRatio {
			t.Errorf("light outer frame against %s (%s): contrast = %.2f:1, want >= %.1f:1",
				surface.name, surface.hex, ratio, minNonTextContrastRatio)
		}
	}

	darkSurfaces := []struct {
		name string
		hex  string
	}{
		{"dark surface", "#27272a"},
		{"dark background", "#18181b"},
	}
	for _, surface := range darkSurfaces {
		ratio := colorContrastRatio(dark, s.Hex(surface.hex))
		if ratio < minNonTextContrastRatio {
			t.Errorf("dark outer frame against %s (%s): contrast = %.2f:1, want >= %.1f:1",
				surface.name, surface.hex, ratio, minNonTextContrastRatio)
		}
	}
}
