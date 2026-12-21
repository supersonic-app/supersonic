package theme

import (
	"image"
	"image/color"
	"math"
	"testing"

	"fyne.io/fyne/v2/theme"
	"github.com/supersonic-app/supersonic/backend"
)

func TestParseHexColorAndColorToHex(t *testing.T) {
	tests := []struct {
		input   string
		want    color.RGBA
		wantHex string
		wantErr bool
	}{
		{"#286ef4", color.RGBA{R: 0x28, G: 0x6E, B: 0xF4, A: 255}, "#286EF4", false},
		{"FF8845", color.RGBA{R: 0xFF, G: 0x88, B: 0x45, A: 255}, "#FF8845", false},
		{"#11223380", color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0x80}, "#112233", false},
		{"#123", color.RGBA{}, "", true},
		{"#ZZZZZZ", color.RGBA{}, "", true},
		{"", color.RGBA{}, "", true},
	}

	for _, tc := range tests {
		got, err := ParseHexColor(tc.input)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseHexColor(%q): expected error, got %v", tc.input, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("ParseHexColor(%q): unexpected error: %v", tc.input, err)
		}
		if got != tc.want {
			t.Errorf("ParseHexColor(%q) = %v, want %v", tc.input, got, tc.want)
		}
		if hexStr := ColorToHex(got); hexStr != tc.wantHex {
			t.Errorf("ColorToHex(%v) = %q, want %q", got, hexStr, tc.wantHex)
		}
	}
}

func TestRgbHslRoundTrip(t *testing.T) {
	samples := []color.RGBA{
		{R: 255, G: 0, B: 0, A: 255},
		{R: 0, G: 255, B: 0, A: 255},
		{R: 0, G: 0, B: 255, A: 255},
		{R: 40, G: 110, B: 244, A: 255},
		{R: 128, G: 128, B: 128, A: 255},
	}
	for _, c := range samples {
		h, s, l := RgbToHslColor(c)
		got := HslToRgb(h, s, l)
		if math.Abs(float64(int(got.R)-int(c.R))) > 2 ||
			math.Abs(float64(int(got.G)-int(c.G))) > 2 ||
			math.Abs(float64(int(got.B)-int(c.B))) > 2 {
			t.Errorf("roundtrip %v -> (%.2f,%.2f,%.2f) -> %v", c, h, s, l, got)
		}
	}
}

func TestEnsureContrast(t *testing.T) {
	bg := color.RGBA{R: 20, G: 20, B: 24, A: 255}
	lowContrastFg := color.RGBA{R: 40, G: 40, B: 50, A: 255}
	adjusted, ratio := EnsureContrast(lowContrastFg, bg, 4.5)
	if ratio < 4.5 {
		t.Errorf("EnsureContrast returned ratio %.2f < 4.5 (color=%v)", ratio, adjusted)
	}
	if actual := GetContrastRatio(adjusted, bg); actual < 4.5 {
		t.Errorf("GetContrastRatio(adjusted, bg) = %.2f < 4.5", actual)
	}
}

func TestGeneratePaletteModes(t *testing.T) {
	for _, mode := range []string{string(AppearanceDark), string(AppearanceLight)} {
		p, err := GeneratePalette("#286EF4", 1.0, 0.5, mode)
		if err != nil {
			t.Fatalf("GeneratePalette(%s) failed: %v", mode, err)
		}
		if p.Background == nil || p.Surface == nil || p.Accent == nil || p.TextPrimary == nil {
			t.Fatalf("GeneratePalette(%s) returned nil color field: %+v", mode, p)
		}
		if ratio := GetContrastRatio(p.TextPrimary, p.Background); ratio < 4.5 {
			t.Errorf("mode %s: TextPrimary/Background contrast %.2f < 4.5", mode, ratio)
		}
	}
}

func TestNormalizeGrayscaleForMode(t *testing.T) {
	darkHex := NormalizeGrayscaleForMode(0.2, string(AppearanceDark))
	lightHex := NormalizeGrayscaleForMode(0.8, string(AppearanceLight))
	if _, err := ParseHexColor(darkHex); err != nil {
		t.Errorf("invalid dark grayscale hex %q: %v", darkHex, err)
	}
	if _, err := ParseHexColor(lightHex); err != nil {
		t.Errorf("invalid light grayscale hex %q: %v", lightHex, err)
	}
}

func TestExtractAccentFromImage(t *testing.T) {
	ex := NewColorExtractor()

	if _, err := ex.ExtractAccentFromImage(nil, string(AppearanceDark)); err == nil {
		t.Error("expected error for nil image")
	}

	makeSolid := func(c color.RGBA) image.Image {
		img := image.NewRGBA(image.Rect(0, 0, 32, 32))
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				img.SetRGBA(x, y, c)
			}
		}
		return img
	}

	hexColor, err := ex.ExtractAccentFromImage(makeSolid(color.RGBA{R: 30, G: 120, B: 230, A: 255}), string(AppearanceDark))
	if err != nil {
		t.Fatalf("ExtractAccentFromImage(blue) error: %v", err)
	}
	if _, err := ParseHexColor(hexColor); err != nil {
		t.Errorf("ExtractAccentFromImage returned invalid hex %q: %v", hexColor, err)
	}

	grayHex, err := ex.ExtractAccentFromImage(makeSolid(color.RGBA{R: 120, G: 120, B: 120, A: 255}), string(AppearanceLight))
	if err != nil {
		t.Fatalf("ExtractAccentFromImage(gray) error: %v", err)
	}
	if _, err := ParseHexColor(grayHex); err != nil {
		t.Errorf("ExtractAccentFromImage(gray) returned invalid hex %q: %v", grayHex, err)
	}
}

func TestGetSliderRanges(t *testing.T) {
	for _, mode := range []string{string(AppearanceDark), string(AppearanceLight), string(AppearanceAuto)} {
		r := GetSliderRanges(mode)
		if r.SatMin >= r.SatMax || r.ContrastMin >= r.ContrastMax {
			t.Errorf("invalid slider ranges for %s: %+v", mode, r)
		}
	}
}

func TestDynamicThemeAutoVariantCache(t *testing.T) {
	if !IsDarkMode(nil) {
		t.Errorf("IsDarkMode(nil) should safely default to true")
	}

	cfg := &backend.ThemeConfig{
		ThemeFile:   ThemeFileDynamic,
		Appearance:  string(AppearanceAuto),
		AccentColor: "#286ef4",
		Saturation:  1.0,
		Contrast:    1.0,
	}
	mt := NewMyTheme(cfg, "")

	darkBg := mt.Color(theme.ColorNameBackground, theme.VariantDark)
	_, _, darkL := RgbToHslColor(darkBg)
	if darkL >= 0.3 {
		t.Errorf("expected dark background for Auto+VariantDark, got L=%.2f", darkL)
	}

	lightBg := mt.Color(theme.ColorNameBackground, theme.VariantLight)
	_, _, lightL := RgbToHslColor(lightBg)
	if lightL <= 0.7 {
		t.Errorf("expected light background for Auto+VariantLight after switching variant, got L=%.2f", lightL)
	}
}
