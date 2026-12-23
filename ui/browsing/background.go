package browsing

import (
	"context"
	"image"
	"image/color"
	"math"
	"sync"

	"github.com/boxes-ltd/imaging"
	"github.com/cenkalti/dominantcolor"
	myTheme "github.com/supersonic-app/supersonic/ui/theme"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
)

// BackgroundManager handles background blur/gradient for pages
type BackgroundManager struct {
	BackgroundImgA     *canvas.Image
	BackgroundImgB     *canvas.Image
	BackgroundGradient *canvas.LinearGradient

	lastSourceImg       image.Image
	cachedBlurredImage  image.Image
	cachedBlurredIsDark bool
	cachedDominantColor color.Color
	mu                  sync.Mutex // protects cache fields, ctx/cancel, and generation

	// Context for cancelling ongoing background processing
	ctx    context.Context
	cancel context.CancelFunc

	// Generation counter to prevent race conditions between goroutines
	generation uint64

	// Active crossfade/fade-out animation (accessed only on UI thread)
	activeAnim *fyne.Animation
}

// NewBackgroundManager creates background widgets
func NewBackgroundManager() *BackgroundManager {
	b := &BackgroundManager{
		BackgroundImgA:     canvas.NewImageFromImage(nil),
		BackgroundImgB:     canvas.NewImageFromImage(nil),
		BackgroundGradient: canvas.NewLinearGradient(color.Transparent, color.Transparent, 0),
	}
	b.BackgroundImgA.Hidden = true
	b.BackgroundImgB.Hidden = true
	// Use Stretch with pre-processed "cover" sized images
	b.BackgroundImgA.FillMode = canvas.ImageFillStretch
	b.BackgroundImgB.FillMode = canvas.ImageFillStretch
	b.ctx, b.cancel = context.WithCancel(context.Background())
	return b
}

// ApplyBackground applies background based on mode: "blur", "gradient", or "disabled"
// When mode is empty, it defaults to gradient behavior (for nowplaying page compatibility)
func (b *BackgroundManager) isCurrentGeneration(gen uint64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.generation == gen
}

func (b *BackgroundManager) stopActiveAnimation() {
	if b.activeAnim != nil {
		b.activeAnim.Stop()
		b.activeAnim = nil
	}
}

func (b *BackgroundManager) ApplyBackground(img image.Image, mode string) {
	// Always cancel in-flight work and advance generation first so disabled/nil cannot be overwritten
	b.mu.Lock()
	if b.cancel != nil {
		b.cancel()
	}
	b.generation++
	currentGen := b.generation
	if img == nil || mode == "disabled" {
		b.ctx, b.cancel = nil, nil
		b.mu.Unlock()
		b.HideImages()
		return
	}
	b.ctx, b.cancel = context.WithCancel(context.Background())
	ctx := b.ctx
	isDark := myTheme.IsDarkMode(fyne.CurrentApp())
	if img != b.lastSourceImg {
		b.lastSourceImg = img
		b.cachedBlurredImage = nil
		b.cachedDominantColor = nil
	} else if b.cachedBlurredImage != nil && b.cachedBlurredIsDark != isDark {
		b.cachedBlurredImage = nil
	}
	cachedImg := b.cachedBlurredImage
	cachedColor := b.cachedDominantColor
	b.mu.Unlock()

	// If blur is requested, apply blurred background
	if mode == "blur" {
		if cachedImg != nil {
			b.applyBlurredBackground(cachedImg)
			return
		}
		go func(ctx context.Context, sourceImg image.Image, gen uint64, dark bool) {
			// Performance optimization: resize to small size first, then blur
			// Use 16:9 aspect ratio to match screen proportions and avoid stretching
			// Fyne will stretch this small image to fill the screen
			resized := imaging.Fill(sourceImg, 128, 72, imaging.Center, imaging.NearestNeighbor)
			flipped := imaging.FlipH(resized)
			adjusted := adjustBrightnessForTheme(flipped)

			select {
			case <-ctx.Done():
				return
			default:
			}

			blurred := imaging.Blur(adjusted, 5.0)

			// Double-check context before writing to cache
			select {
			case <-ctx.Done():
				return
			default:
			}

			b.mu.Lock()
			// Only cache if generation hasn't changed (no newer request started)
			if b.generation == gen {
				b.cachedBlurredImage = blurred
				b.cachedBlurredIsDark = dark
			}
			b.mu.Unlock()

			select {
			case <-ctx.Done():
				return
			default:
				fyne.Do(func() {
					if b.isCurrentGeneration(gen) {
						b.applyBlurredBackground(blurred)
					}
				})
			}
		}(ctx, img, currentGen, isDark)
	} else {
		// Default to gradient (handles mode="gradient" and mode="" for nowplaying)
		if cachedColor != nil {
			// Even for cached colors, re-apply theme adjustment
			// Theme may have changed since color was cached
			adjusted := adjustColorForTheme(cachedColor)
			b.applyGradientBackground(adjusted)
			return
		}
		go func(ctx context.Context, sourceImg image.Image, gen uint64) {
			c := dominantcolor.Find(sourceImg)
			// Adjust the extracted color based on theme
			adjusted := adjustColorForTheme(c)

			// Double-check context before writing to cache
			select {
			case <-ctx.Done():
				return
			default:
			}

			b.mu.Lock()
			// Only cache if generation hasn't changed (no newer request started)
			if b.generation == gen {
				b.cachedDominantColor = c
			}
			b.mu.Unlock()

			select {
			case <-ctx.Done():
				return
			default:
				fyne.Do(func() {
					if b.isCurrentGeneration(gen) {
						b.applyGradientBackground(adjusted)
					}
				})
			}
		}(ctx, img, currentGen)
	}
}

// HideImages hides all background visuals (images and gradient) and stops any active transition
func (b *BackgroundManager) HideImages() {
	b.stopActiveAnimation()
	if !b.BackgroundImgA.Hidden {
		b.BackgroundImgA.Hide()
	}
	if !b.BackgroundImgB.Hidden {
		b.BackgroundImgB.Hide()
	}
	if !b.BackgroundGradient.Hidden {
		b.BackgroundGradient.Hide()
	}
}

// adjustBrightnessForTheme adjusts image brightness based on current theme
// Uses the palette's background lightness as reference for coherent styling
func adjustBrightnessForTheme(img image.Image) image.Image {
	// Use centralized theme detection
	isDark := myTheme.IsDarkMode(fyne.CurrentApp())

	// Get the current theme to access palette
	appTheme := fyne.CurrentApp().Settings().Theme()
	var targetLuminance float64

	if themePtr, ok := appTheme.(*myTheme.MyTheme); ok && themePtr.GetConfig().ThemeFile == myTheme.ThemeFileDynamic {
		// Reuse MyTheme's cached palette color rather than regenerating the palette on every blur
		pageBg := themePtr.Color(myTheme.ColorNamePageBackground, fyne.CurrentApp().Settings().ThemeVariant())
		if pageBg != nil {
			r, g, b, _ := pageBg.RGBA()
			targetLuminance = (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 65535.0
		}
	}

	if targetLuminance == 0 {
		// Fallback to default behavior
		if isDark {
			return imaging.AdjustBrightness(img, -40.0)
		}
		return imaging.AdjustBrightness(img, 30.0)
	}

	// Calculate adjustment needed to match target luminance
	// Assuming average image has ~0.5 luminance
	adjustment := (targetLuminance - 0.5) * 100 // Scale to imaging adjustment range
	return imaging.AdjustBrightness(img, adjustment)
}

// adjustColorForTheme adjusts the extracted dominant color for theme coherence
// It creates a soft glow by locking the luminance away from text colors,
// guaranteeing legibility without needing complex clash-detection hacks.
func adjustColorForTheme(c color.Color) color.Color {
	// Use centralized theme detection from theme package
	isDark := myTheme.IsDarkMode(fyne.CurrentApp())

	cH, cS, _ := myTheme.RgbToHslColor(c)

	// Premium UI: Smooth, tasteful color tint instead of raw dominant color
	// Cap saturation so it's elegant (not garish or neon)
	targetS := math.Min(cS, 0.65)
	if targetS < 0.15 {
		targetS = 0.15 // Prevent it from being entirely grayscale
	}

	// Strict Luminance for guaranteed contrast and premium "glow" look
	var targetL float64
	if isDark {
		targetL = 0.16 // Dark, rich glow (contrasts with white text)
	} else {
		targetL = 0.88 // Soft, pastel glow (contrasts with black text)
	}

	result := myTheme.HslToRgb(cH, targetS, targetL)
	return result
}

// SetGradientEndColor sets the end color of the gradient (should be theme background)
func (b *BackgroundManager) SetGradientEndColor(c color.Color) {
	b.BackgroundGradient.EndColor = c
	b.BackgroundGradient.Refresh()
}

// ensureGradientEndColor sets the EndColor to theme background if it's currently zero/transparent
func (b *BackgroundManager) ensureGradientEndColor() {
	cr, cg, cb, ca := b.BackgroundGradient.EndColor.RGBA()
	// Check if color is zero/transparent (all components zero)
	if cr == 0 && cg == 0 && cb == 0 && ca == 0 {
		b.BackgroundGradient.EndColor = theme.Color(theme.ColorNameBackground)
	}
}

// applyBlurredBackground applies a pre-processed blurred image with smooth transition
func (b *BackgroundManager) applyBlurredBackground(blurred image.Image) {
	b.stopActiveAnimation()
	// Check if coming from gradient mode (images were hidden)
	fromGradient := b.BackgroundImgA.Hidden && b.BackgroundImgB.Hidden

	// Make gradient transparent so images show through
	b.BackgroundGradient.StartColor = color.Transparent
	b.BackgroundGradient.Refresh()

	if fromGradient {
		// Coming from gradient: just show the image immediately, no crossfade
		b.BackgroundImgA.Hidden = false
		b.BackgroundImgB.Hidden = false
		b.BackgroundImgA.Image = blurred
		b.BackgroundImgB.Image = blurred
		b.BackgroundImgA.Translucency = 0.0
		b.BackgroundImgB.Translucency = 0.0
		b.BackgroundImgA.Refresh()
		b.BackgroundImgB.Refresh()
	} else {
		// Already showing blurred: crossfade to new image
		b.BackgroundImgA.Hidden = false
		b.BackgroundImgB.Hidden = false
		b.BackgroundImgA.Image = b.BackgroundImgB.Image
		b.BackgroundImgB.Image = blurred
		b.BackgroundImgA.Translucency = 0.0
		b.BackgroundImgB.Translucency = 1.0
		b.BackgroundImgA.Refresh()
		b.BackgroundImgB.Refresh()

		b.activeAnim = fyne.NewAnimation(myTheme.AnimationDurationMedium, func(f float32) {
			b.BackgroundImgA.Translucency = float64(f)
			b.BackgroundImgB.Translucency = float64(1 - f)
			b.BackgroundImgA.Refresh()
			b.BackgroundImgB.Refresh()
		})
		b.activeAnim.Start()
	}
}

// applyGradientBackground applies a gradient with the given dominant color
// The EndColor of the gradient should be set by the caller (page) to match the theme background
func (b *BackgroundManager) applyGradientBackground(c color.Color) {
	b.ensureGradientEndColor()
	// Compare colors by RGBA values (handles different color types)
	cr, cg, cb, ca := c.RGBA()
	sr, sg, sb, sa := b.BackgroundGradient.StartColor.RGBA()
	if cr == sr && cg == sg && cb == sb && ca == sa && b.BackgroundImgA.Hidden && b.BackgroundImgB.Hidden {
		return
	}

	b.stopActiveAnimation()

	// Ensure gradient is visible and set StartColor to the dominant color
	b.BackgroundGradient.Hidden = false
	b.BackgroundGradient.StartColor = c
	b.BackgroundGradient.Refresh()

	// If both images are already hidden, no fade-out animation is needed
	wasHiddenA := b.BackgroundImgA.Hidden
	wasHiddenB := b.BackgroundImgB.Hidden
	if wasHiddenA && wasHiddenB {
		return
	}

	// Animate visible blur image(s) fading out to reveal the gradient smoothly
	startTranslucencyA := b.BackgroundImgA.Translucency
	startTranslucencyB := b.BackgroundImgB.Translucency

	b.activeAnim = fyne.NewAnimation(myTheme.AnimationDurationMedium, func(f float32) {
		if !wasHiddenA {
			b.BackgroundImgA.Translucency = startTranslucencyA + (1-startTranslucencyA)*float64(f)
			b.BackgroundImgA.Refresh()
		}
		if !wasHiddenB {
			b.BackgroundImgB.Translucency = startTranslucencyB + (1-startTranslucencyB)*float64(f)
			b.BackgroundImgB.Refresh()
		}
		if f >= 0.99 {
			b.BackgroundImgA.Hide()
			b.BackgroundImgB.Hide()
		}
	})
	b.activeAnim.Start()
}
