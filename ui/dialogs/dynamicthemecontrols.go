package dialogs

import (
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	myTheme "github.com/supersonic-app/supersonic/ui/theme"
	"github.com/supersonic-app/supersonic/ui/util"
)

const defaultDynamicAccentHex = "#286EF4" // Classic Supersonic blue

// dynamicThemeControls encapsulates the accent hue, saturation, contrast sliders
// and live palette preview shown when the Dynamic theme is active.
type dynamicThemeControls struct {
	container        *fyne.Container
	hueSlider        *widget.Slider
	saturationSlider *widget.Slider
	contrastSlider   *widget.Slider
	updatePreview    func()
}

func (s *SettingsDialog) newDynamicThemeControls() *dynamicThemeControls {
	if s.config.Theme.AccentColor == "" {
		s.config.Theme.AccentColor = defaultDynamicAccentHex
	}

	hueSlider := widget.NewSlider(0, 360)
	hueSlider.Step = 1
	hueSlider.SetValue(hexToPerceptualHue(s.config.Theme.AccentColor))

	// Widths for: Background, Surface, SurfaceHover, Accent, TextSecondary, TextPrimary
	swatchWidths := []float32{20, 20, 20, 30, 20, 20}
	previewRects := make([]*canvas.Rectangle, 0, len(swatchWidths))
	swatchesContainer := container.NewHBox()
	for _, w := range swatchWidths {
		rect := canvas.NewRectangle(color.Transparent)
		rect.SetMinSize(fyne.NewSize(w, 24))
		rect.CornerRadius = theme.InputRadiusSize()
		previewRects = append(previewRects, rect)
		swatchesContainer.Add(rect)
	}

	previewBg := canvas.NewRectangle(color.Transparent)
	previewBg.SetMinSize(fyne.NewSize(130, 28))
	previewBg.CornerRadius = theme.InputRadiusSize()

	palettePreview := container.NewStack(
		previewBg,
		container.NewPadded(swatchesContainer),
	)

	updatePalettePreview := func() {
		palette, err := myTheme.GeneratePalette(
			s.config.Theme.AccentColor,
			s.config.Theme.Saturation,
			s.config.Theme.Contrast,
			s.config.Theme.Appearance,
		)
		if err != nil {
			c := parseHexOrDefault(s.config.Theme.AccentColor)
			for _, rect := range previewRects {
				rect.FillColor = c
				rect.Refresh()
			}
			previewBg.FillColor = c
			previewBg.Refresh()
			return
		}

		colors := []color.Color{
			palette.Background,
			palette.Surface,
			palette.SurfaceHover,
			palette.Accent,
			palette.TextSecondary,
			palette.TextPrimary,
		}
		var avgR, avgG, avgB int
		for i, c := range colors {
			previewRects[i].FillColor = c
			previewRects[i].Refresh()
			r, g, b, _ := c.RGBA()
			avgR += int(r >> 8)
			avgG += int(g >> 8)
			avgB += int(b >> 8)
		}
		previewBg.FillColor = color.RGBA{
			R: uint8(avgR / len(colors)),
			G: uint8(avgG / len(colors)),
			B: uint8(avgB / len(colors)),
			A: 255,
		}
		previewBg.Refresh()
	}
	updatePalettePreview()

	var debounceTimer *time.Timer
	hueSlider.OnChanged = func(perceptualHue float64) {
		linearHue := perceptualHueToLinear(perceptualHue)
		s.config.Theme.AccentColor = myTheme.ColorToHex(myTheme.HslToRgb(linearHue, 1.0, 0.5))

		if debounceTimer != nil {
			debounceTimer.Stop()
		}
		debounceTimer = time.AfterFunc(50*time.Millisecond, func() {
			fyne.Do(updatePalettePreview)
		})
		if s.OnAccentColorChanged != nil {
			s.OnAccentColorChanged()
		}
	}

	initRanges := myTheme.GetSliderRanges(s.config.Theme.Appearance)

	saturationSlider := widget.NewSlider(initRanges.SatMin, initRanges.SatMax)
	saturationSlider.Step = 0.05
	saturationSlider.SetValue(max(initRanges.SatMin, min(s.config.Theme.Saturation, initRanges.SatMax)))
	saturationSlider.OnChanged = func(f float64) {
		s.config.Theme.Saturation = f
		updatePalettePreview()
		if s.OnAccentColorChanged != nil {
			s.OnAccentColorChanged()
		}
	}

	contrastSlider := widget.NewSlider(initRanges.ContrastMin, initRanges.ContrastMax)
	contrastSlider.Step = 0.05
	contrastSlider.SetValue(max(initRanges.ContrastMin, min(s.config.Theme.Contrast, initRanges.ContrastMax)))
	contrastSlider.OnChanged = func(f float64) {
		s.config.Theme.Contrast = f
		updatePalettePreview()
		if s.OnAccentColorChanged != nil {
			s.OnAccentColorChanged()
		}
	}

	extractBtn := widget.NewButton(lang.L("Extract from playing track"), func() {
		if s.OnExtractFromCover != nil {
			if extractedHex := s.OnExtractFromCover(); extractedHex != "" {
				s.config.Theme.AccentColor = extractedHex
				hueSlider.SetValue(hexToPerceptualHue(extractedHex))
				updatePalettePreview()
			}
		}
	})

	ctr := container.NewVBox(
		s.newSectionSeparator(),
		widget.NewRichText(&widget.TextSegment{Text: lang.L("Accent Color"), Style: util.BoldRichTextStyle}),
		container.NewBorder(nil, nil, nil,
			container.NewHBox(palettePreview, util.NewHSpace(10), extractBtn),
			hueSlider,
		),
		container.NewGridWithColumns(2,
			container.NewBorder(nil, nil, widget.NewLabel(lang.L("Saturation")), nil, saturationSlider),
			container.NewBorder(nil, nil, widget.NewLabel(lang.L("Contrast")), nil, contrastSlider),
		),
	)

	return &dynamicThemeControls{
		container:        ctr,
		hueSlider:        hueSlider,
		saturationSlider: saturationSlider,
		contrastSlider:   contrastSlider,
		updatePreview:    updatePalettePreview,
	}
}

func (d *dynamicThemeControls) SetVisible(visible bool) {
	if visible {
		d.hueSlider.Enable()
		d.saturationSlider.Enable()
		d.contrastSlider.Enable()
		d.container.Show()
	} else {
		d.hueSlider.Disable()
		d.saturationSlider.Disable()
		d.contrastSlider.Disable()
		d.container.Hide()
	}
	d.container.Refresh()
}

func parseHexOrDefault(hexStr string) color.Color {
	if c, err := myTheme.ParseHexColor(hexStr); err == nil {
		return c
	}
	return color.RGBA{R: 0x28, G: 0x6E, B: 0xF4, A: 255}
}

func hexToPerceptualHue(hexStr string) float64 {
	c := parseHexOrDefault(hexStr)
	h, _, _ := myTheme.RgbToHslColor(c)
	return linearHueToPerceptual(h)
}

// perceptualHueToLinear maps a perceptually-uniform slider value (0-360) to linear HSL hue.
func perceptualHueToLinear(perceptual float64) float64 {
	n := perceptual / 360.0
	var linear float64
	switch {
	case n < 0.3:
		linear = n * (0.25 / 0.3)
	case n < 0.5:
		linear = 0.25 + (n-0.3)*(0.25/0.2)
	case n < 0.7:
		linear = 0.5 + (n-0.5)*(0.25/0.2)
	default:
		linear = 0.75 + (n-0.7)*(0.25/0.3)
	}
	return linear * 360.0
}

// linearHueToPerceptual is the inverse of perceptualHueToLinear.
func linearHueToPerceptual(linear float64) float64 {
	n := linear / 360.0
	var perceptual float64
	switch {
	case n < 0.25:
		perceptual = n * (0.3 / 0.25)
	case n < 0.5:
		perceptual = 0.3 + (n-0.25)*(0.2/0.25)
	case n < 0.75:
		perceptual = 0.5 + (n-0.5)*(0.2/0.25)
	default:
		perceptual = 0.7 + (n-0.75)*(0.3/0.25)
	}
	return perceptual * 360.0
}
