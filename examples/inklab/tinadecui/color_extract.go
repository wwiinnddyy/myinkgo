package tinadecui

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ExtractBrandSeed extracts a distinctive chromatic brand seed color preferring
// banner (poster-first) and automatically falling back to icon when banner is
// nil or monochrome/grayscale/low-chroma. If both images are nil or achromatic,
// it returns (fallback, false) (defaulting fallback to Awesome Emerald #10b981
// when fallback is transparent).
func ExtractBrandSeed(banner image.Image, icon image.Image, fallback style.Color) (style.Color, bool) {
	if fallback.A == 0 {
		fallback = style.Hex("#10b981")
	}
	if seed, ok := extractChromaticSeed(banner); ok {
		return seed, true
	}
	if seed, ok := extractChromaticSeed(icon); ok {
		return seed, true
	}
	return fallback, false
}

// ExtractBrandSeedFromBytes decodes optional banner and icon image bytes
// (PNG/JPEG/GIF) and runs ExtractBrandSeed.
func ExtractBrandSeedFromBytes(bannerBytes, iconBytes []byte, fallback style.Color) (style.Color, bool) {
	return ExtractBrandSeed(decodeImageBytes(bannerBytes), decodeImageBytes(iconBytes), fallback)
}

func decodeImageBytes(data []byte) image.Image {
	if len(data) == 0 {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	return img
}

// extractChromaticSeed downsamples img, discards transparent, extreme dark/light,
// and low-saturation neutral gray pixels, quantizes into 36 hue buckets (10 deg),
// and picks the most distinctive chromatic seed weighted by Chroma * coverage.
func extractChromaticSeed(img image.Image) (style.Color, bool) {
	if img == nil {
		return style.Color{}, false
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return style.Color{}, false
	}

	stepX := max(1, w/48)
	stepY := max(1, h/48)

	const bins = 36
	var weightSum [bins]float64
	var hueSin [bins]float64
	var hueCos [bins]float64
	var satSum [bins]float64
	var litSum [bins]float64
	var pixelCount [bins]int

	var totalOpaque int
	var totalChromatic int

	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		for x := b.Min.X; x < b.Max.X; x += stepX {
			r16, g16, b16, a16 := img.At(x, y).RGBA()
			if a16 < 0x8000 { // skip alpha < 128
				continue
			}
			totalOpaque++
			af := float64(a16)
			rf := clampUnit(float64(r16) / af)
			gf := clampUnit(float64(g16) / af)
			bf := clampUnit(float64(b16) / af)

			maxC := math.Max(rf, math.Max(gf, bf))
			minC := math.Min(rf, math.Min(gf, bf))
			chroma := maxC - minC

			hue, sat, lit := rgbToHSL(rf, gf, bf)
			// Filter out extreme dark/light and low-saturation neutral grays.
			if chroma < 0.14 || sat < 0.18 || lit < 0.08 || lit > 0.92 {
				continue
			}
			totalChromatic++

			// Favor clear mid-tone chromatic pixels while letting vivid poster
			// highlights/accents score cleanly via Chroma * coverage.
			midLight := 1.0 - math.Abs(lit-0.52)*1.25
			if midLight < 0.25 {
				midLight = 0.25
			}
			wt := chroma * sat * midLight
			idx := int(math.Floor(hue/10.0)) % bins
			if idx < 0 {
				idx += bins
			}
			rad := hue * math.Pi / 180.0
			weightSum[idx] += wt
			hueSin[idx] += math.Sin(rad) * wt
			hueCos[idx] += math.Cos(rad) * wt
			satSum[idx] += sat * wt
			litSum[idx] += lit * wt
			pixelCount[idx]++
		}
	}

	if totalOpaque == 0 || totalChromatic == 0 {
		return style.Color{}, false
	}
	// Require at least ~0.8% chromatic coverage so monochrome images with tiny
	// compression artifacts fall back cleanly.
	if float64(totalChromatic)/float64(totalOpaque) < 0.008 {
		return style.Color{}, false
	}

	// Score each bucket by weighted chroma * coverage (combining neighboring
	// ±10 deg bin gently to avoid bucket-boundary splits).
	bestBin := -1
	bestScore := 0.0
	for i := 0; i < bins; i++ {
		if weightSum[i] <= 0 {
			continue
		}
		prev := (i + bins - 1) % bins
		next := (i + 1) % bins
		score := weightSum[i] + 0.30*(weightSum[prev]+weightSum[next])
		if score > bestScore {
			bestScore = score
			bestBin = i
		}
	}
	if bestBin < 0 || weightSum[bestBin] <= 0 {
		return style.Color{}, false
	}

	wBest := weightSum[bestBin]
	avgHue := math.Atan2(hueSin[bestBin]/wBest, hueCos[bestBin]/wBest) * 180.0 / math.Pi
	if avgHue < 0 {
		avgHue += 360.0
	}
	avgSat := clampRange(satSum[bestBin]/wBest, 0.45, 0.90)
	avgLit := clampRange(litSum[bestBin]/wBest, 0.36, 0.58)
	r, g, bl := hslToRGB(avgHue, avgSat, avgLit)
	return style.RGB(
		uint8(math.Round(r*255)),
		uint8(math.Round(g*255)),
		uint8(math.Round(bl*255)),
	), true
}

// DeriveSeedAccent calibrates an extracted brand seed color into a balanced,
// WCAG AA (>= 4.5:1) CustomAccent palette for Light or Dark mode, with a 100%
// opaque (A = 255) AccentSoft fill pre-blended over Panel so DirectWrite
// ClearType remains crisp everywhere.
func DeriveSeedAccent(seed style.Color, mode Mode) CustomAccent {
	if seed.A == 0 {
		seed = style.Hex("#10b981")
	}
	h, s, _ := rgbToHSL(float64(seed.R)/255.0, float64(seed.G)/255.0, float64(seed.B)/255.0)
	// Ensure achromatic seeds fall back to Emerald hue rather than dead gray.
	if s < 0.14 {
		h, s = 160.0, 0.72
	}

	dark := mode == ModeDark
	white := style.Hex("#ffffff")
	inkDark := style.Hex("#09090b")

	var basePanel style.Color
	var primary, hover, pressed, textCol, soft, softText style.Color

	if !dark {
		basePanel = style.Hex("#ffffff")
		// Calibrate Light accent: rich, refined, never harsh neon or washed-out pastel.
		sat := clampRange(s*0.92, 0.56, 0.84)
		lit := 0.40
		primary = hslColor(h, sat, lit)
		textCol = bestContrastInk(primary, white, inkDark)
		// Guarantee >= 4.5:1 contrast for primary, hover, and pressed CTA surfaces.
		if textCol == white {
			for lit > 0.22 && ContrastRatio(white, primary) < 4.7 {
				lit -= 0.02
				primary = hslColor(h, sat, lit)
			}
			hover = hslColor(h, sat, clampRange(lit-0.05, 0.18, 0.55))
			pressed = hslColor(h, sat, clampRange(lit-0.10, 0.14, 0.50))
		} else {
			for lit < 0.72 && ContrastRatio(inkDark, primary) < 4.7 {
				lit += 0.02
				primary = hslColor(h, sat, lit)
			}
			hover = hslColor(h, sat, clampRange(lit-0.04, 0.42, 0.76))
			pressed = hslColor(h, sat, clampRange(lit-0.08, 0.38, 0.72))
			if ContrastRatio(inkDark, pressed) < 4.5 {
				hover = hslColor(h, sat, clampRange(lit+0.04, 0.45, 0.80))
				pressed = hslColor(h, sat, clampRange(lit+0.08, 0.48, 0.84))
			}
		}

		// Opaque A=255 soft wash over white Panel + high-contrast dark chromatic ink
		soft = blendOverOpaque(primary.Alpha(0.11), basePanel)
		softLit := clampRange(lit-0.08, 0.20, 0.36)
		softText = hslColor(h, clampRange(sat, 0.60, 0.88), softLit)
		for softLit > 0.16 && ContrastRatio(softText, soft) < 5.0 {
			softLit -= 0.02
			softText = hslColor(h, clampRange(sat, 0.60, 0.88), softLit)
		}
	} else {
		basePanel = style.Hex("#141417")
		// Calibrate Dark accent: vivid yet refined against deep zinc #141417.
		sat := clampRange(s*0.95, 0.58, 0.86)
		lit := 0.58
		primary = hslColor(h, sat, lit)
		textCol = bestContrastInk(primary, white, inkDark)
		if textCol == inkDark {
			for lit < 0.76 && ContrastRatio(inkDark, primary) < 4.8 {
				lit += 0.02
				primary = hslColor(h, sat, lit)
			}
			hover = hslColor(h, sat, clampRange(lit+0.05, 0.48, 0.82))
			pressed = hslColor(h, sat, clampRange(lit-0.05, 0.44, 0.74))
			if ContrastRatio(inkDark, pressed) < 4.5 {
				pressed = hslColor(h, sat, clampRange(lit+0.09, 0.52, 0.86))
			}
		} else {
			for lit > 0.34 && ContrastRatio(white, primary) < 4.8 {
				lit -= 0.02
				primary = hslColor(h, sat, lit)
			}
			hover = hslColor(h, sat, clampRange(lit-0.05, 0.28, 0.60))
			pressed = hslColor(h, sat, clampRange(lit-0.10, 0.24, 0.55))
		}

		// Opaque A=255 soft wash over dark #141417 Panel + luminous readable ink
		soft = blendOverOpaque(primary.Alpha(0.16), basePanel)
		softLit := clampRange(lit+0.12, 0.66, 0.80)
		softText = hslColor(h, clampRange(sat, 0.60, 0.88), softLit)
		for softLit < 0.88 && ContrastRatio(softText, soft) < 5.0 {
			softLit += 0.02
			softText = hslColor(h, clampRange(sat, 0.60, 0.88), softLit)
		}
	}

	return CustomAccent{
		Primary:  primary,
		Hover:    hover,
		Pressed:  pressed,
		Text:     textCol,
		Soft:     soft,
		SoftText: softText,
		Border:   primary.Alpha(0.30),
		Focus:    primary.Alpha(0.45),
	}
}

func hslColor(h, s, l float64) style.Color {
	r, g, b := hslToRGB(h, s, l)
	return style.RGB(
		uint8(math.Round(r*255)),
		uint8(math.Round(g*255)),
		uint8(math.Round(b*255)),
	)
}

func bestContrastInk(bg, lightInk, darkInk style.Color) style.Color {
	if ContrastRatio(lightInk, bg) >= ContrastRatio(darkInk, bg) {
		return lightInk
	}
	return darkInk
}

// DominantAmbientColor extracts a tasteful, muted ambient glow color from img
// suitable for App Store hero and detail headers when an app does not provide a
// custom promo banner.
//
// In Light mode (dark == false), the extracted hue is normalized into a soft,
// luminous pastel tint that preserves crisp dark-ink readability. In Dark mode
// (dark == true), it is normalized into a deep, atmospheric wash that preserves
// crisp light-ink readability. Monochrome or nil images fall back to a refined
// neutral slate tint.
func DominantAmbientColor(img image.Image, dark bool) style.Color {
	if img == nil {
		return defaultAmbientColor(dark)
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return defaultAmbientColor(dark)
	}

	stepX := max(1, w/32)
	stepY := max(1, h/32)

	const bins = 24
	var weightSum [bins]float64
	var hueSin [bins]float64
	var hueCos [bins]float64
	var satSum [bins]float64
	var lightSum [bins]float64

	var totalChromatic float64

	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		for x := b.Min.X; x < b.Max.X; x++ {
			if (x-b.Min.X)%stepX != 0 {
				continue
			}
			r16, g16, b16, a16 := img.At(x, y).RGBA()
			if a16 < 0x8000 { // ignore transparent pixels (< 50% alpha)
				continue
			}
			// Un-premultiply RGBA16 to sRGB [0, 1].
			af := float64(a16)
			rf := clampUnit(float64(r16) / af)
			gf := clampUnit(float64(g16) / af)
			bf := clampUnit(float64(b16) / af)

			hue, sat, lit := rgbToHSL(rf, gf, bf)
			// Skip near-white, near-black, and neutral gray pixels so icon
			// backgrounds or borders do not drown out the brand hue.
			if sat < 0.14 || lit < 0.08 || lit > 0.93 {
				continue
			}
			// Favor mid-lightness vivid pixels.
			midWeight := 1.0 - math.Abs(lit-0.5)*1.4
			if midWeight < 0.15 {
				midWeight = 0.15
			}
			wt := sat * sat * midWeight
			idx := int(math.Floor(hue/15.0)) % bins
			if idx < 0 {
				idx += bins
			}
			rad := hue * math.Pi / 180.0
			weightSum[idx] += wt
			hueSin[idx] += math.Sin(rad) * wt
			hueCos[idx] += math.Cos(rad) * wt
			satSum[idx] += sat * wt
			lightSum[idx] += lit * wt
			totalChromatic += wt
		}
	}

	if totalChromatic < 0.01 {
		return defaultAmbientColor(dark)
	}

	bestBin := 0
	for i := 1; i < bins; i++ {
		if weightSum[i] > weightSum[bestBin] {
			bestBin = i
		}
	}
	wBest := weightSum[bestBin]
	if wBest <= 0 {
		return defaultAmbientColor(dark)
	}

	avgHue := math.Atan2(hueSin[bestBin]/wBest, hueCos[bestBin]/wBest) * 180.0 / math.Pi
	if avgHue < 0 {
		avgHue += 360.0
	}
	avgSat := satSum[bestBin] / wBest

	return tuneAmbientHSL(avgHue, avgSat, dark)
}

// DominantAmbientColorFromBytes decodes PNG, JPEG, or GIF image bytes and
// returns DominantAmbientColor(img, dark). Invalid or empty bytes return a
// tasteful neutral ambient fallback.
func DominantAmbientColorFromBytes(data []byte, dark bool) style.Color {
	if len(data) == 0 {
		return defaultAmbientColor(dark)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil || img == nil {
		return defaultAmbientColor(dark)
	}
	return DominantAmbientColor(img, dark)
}

// AmbientHeaderGradient builds a soft, borderless Oklab linear gradient from a
// dominant ambient color into the host surface color for App Store Detail and
// banner-less Hero headers.
func AmbientHeaderGradient(ambient, surface style.Color, dark bool) ui.LinearGradient {
	if ambient.A == 0 {
		ambient = defaultAmbientColor(dark)
	}
	if surface.A == 0 {
		if dark {
			surface = style.Hex("#141417")
		} else {
			surface = style.Hex("#ffffff")
		}
	}
	mid := blendColors(ambient, surface, 0.45)
	return ui.LinearGradient{
		Angle: 155,
		Oklab: true,
		Stops: []ui.GradientStop{
			{Color: ambient, At: 0},
			{Color: mid, At: 0.58},
			{Color: surface, At: 1},
		},
	}
}

func defaultAmbientColor(dark bool) style.Color {
	if dark {
		return style.Hex("#1b2530")
	}
	return style.Hex("#e7eff6")
}

func tuneAmbientHSL(hue, sat float64, dark bool) style.Color {
	var targetS, targetL float64
	if dark {
		targetS = clampRange(sat*0.58, 0.26, 0.48)
		targetL = 0.20
	} else {
		targetS = clampRange(sat*0.52, 0.22, 0.44)
		targetL = 0.87
	}
	r, g, b := hslToRGB(hue, targetS, targetL)
	return style.RGB(
		uint8(math.Round(r*255)),
		uint8(math.Round(g*255)),
		uint8(math.Round(b*255)),
	)
}

func blendColors(a, b style.Color, t float64) style.Color {
	mix := func(x, y uint8) uint8 {
		v := float64(x)*(1-t) + float64(y)*t
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v + 0.5)
	}
	return style.RGBA(mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B), float32(float64(mix(a.A, b.A))/255.0))
}

func clampUnit(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampRange(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func rgbToHSL(r, g, b float64) (h, s, l float64) {
	maxC := math.Max(r, math.Max(g, b))
	minC := math.Min(r, math.Min(g, b))
	l = (maxC + minC) / 2.0
	if maxC == minC {
		return 0, 0, l
	}
	d := maxC - minC
	if l > 0.5 {
		s = d / (2.0 - maxC - minC)
	} else {
		s = d / (maxC + minC)
	}
	switch maxC {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	case b:
		h = (r-g)/d + 4
	}
	h *= 60.0
	return h, s, l
}

func hslToRGB(h, s, l float64) (r, g, b float64) {
	if s == 0 {
		return l, l, l
	}
	var q float64
	if l < 0.5 {
		q = l * (1 + s)
	} else {
		q = l + s - l*s
	}
	p := 2*l - q
	hk := math.Mod(h, 360.0) / 360.0
	if hk < 0 {
		hk += 1
	}
	hue2rgb := func(t float64) float64 {
		if t < 0 {
			t += 1
		}
		if t > 1 {
			t -= 1
		}
		switch {
		case t < 1.0/6.0:
			return p + (q-p)*6*t
		case t < 1.0/2.0:
			return q
		case t < 2.0/3.0:
			return p + (q-p)*(2.0/3.0-t)*6
		default:
			return p
		}
	}
	return clampUnit(hue2rgb(hk + 1.0/3.0)), clampUnit(hue2rgb(hk)), clampUnit(hue2rgb(hk - 1.0/3.0))
}
