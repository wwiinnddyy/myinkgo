// Package tinadecui implements the TinadecOffice pure Monochrome Zinc design
// system on top of github.com/egoist/mygo/ui (pure Go, CGO_ENABLED=0).
//
// Business applications consume semantic Tokens, shell primitives, and
// reusable widgets from this package instead of hardcoding colors, radii,
// spacing, or interaction chrome.
package tinadecui

import (
	"math"

	"github.com/egoist/mygo/style"
)

// Corner radii (in DIPs), aligned with TinadecOffice geometry tokens.
const (
	RadiusControl   float32 = 6
	RadiusControlMD float32 = 8
	RadiusCard      float32 = 10
	RadiusIsland    float32 = 12
	RadiusPill      float32 = 999
)

// Standard control heights (in DIPs).
const (
	HeightXS float32 = 26
	HeightSM float32 = 30
	HeightMD float32 = 34
	HeightLG float32 = 40
)

// Spacing grid base unit (4px) and Plan B shell layout defaults.
const (
	Unit                  float32 = 4
	NavRailWidth          float32 = 64
	SubSidebarWidth       float32 = 228
	InspectorWidth        float32 = 340
	HeaderBarHeight       float32 = 48
	DefaultTitleBarHeight float32 = 44
)

// Typography scale defaults (in DIPs).
const (
	FontPageTitle float32 = 28
	FontSection   float32 = 17
	FontBody      float32 = 15
	FontCompact   float32 = 13.5
	FontMeta      float32 = 12.5
	FontMetric    float32 = 22
)

// Continuous variable body font scaling bounds & step sizes (in DIPs).
const (
	MinBodyFont      float32 = 12
	MaxBodyFont      float32 = 22
	DefaultBodyFont  float32 = FontBody // 15
	FontSliderStep   float32 = 0.5
	FontShortcutStep float32 = 1.0
)

// ClampBodyFont clamps a requested body font size (in DIPs) into the supported
// continuous [MinBodyFont (12), MaxBodyFont (22)] range with 0.5 DIP step
// precision. Non-positive values normalize to DefaultBodyFont (15).
func ClampBodyFont(v float32) float32 {
	if v <= 0 {
		return DefaultBodyFont
	}
	v = float32(math.Round(float64(v)/float64(FontSliderStep)) * float64(FontSliderStep))
	if v < MinBodyFont {
		return MinBodyFont
	}
	if v > MaxBodyFont {
		return MaxBodyFont
	}
	return v
}

// StepBodyFont steps current by delta * FontShortcutStep (1.0 DIP per unit),
// clamped cleanly to [MinBodyFont (12), MaxBodyFont (22)] with 0.5 DIP precision.
func StepBodyFont(current float32, delta int) float32 {
	return StepBodyFontBy(current, float32(delta)*FontShortcutStep)
}

// StepBodyFontBy steps current by an arbitrary DIP delta (e.g. ±0.5 or ±1.0),
// clamped cleanly to [MinBodyFont (12), MaxBodyFont (22)] with 0.5 DIP precision.
func StepBodyFontBy(current, delta float32) float32 {
	return ClampBodyFont(ClampBodyFont(current) + delta)
}

// FontScalePercent returns the rounded percentage scale of size relative to
// DefaultBodyFont (15 DIP = 100%).
func FontScalePercent(size float32) int {
	cur := ClampBodyFont(size)
	return int(math.Round(float64(cur / DefaultBodyFont * 100)))
}

// Motion durations (in milliseconds).
const (
	MotionMicro    = 120
	MotionStandard = 180
	MotionPage     = 280
)

// Space returns n units of the 4px spacing grid.
func Space(n float32) float32 { return n * Unit }

// TypeScale holds the six semantic typography sizes of TinadecUI.
type TypeScale struct {
	PageTitle float32
	Section   float32
	Body      float32
	Compact   float32
	Meta      float32
	Metric    float32
}

// DefaultTypeScale returns the standard TinadecOffice typography scale.
func DefaultTypeScale() TypeScale {
	return TypeScale{
		PageTitle: FontPageTitle,
		Section:   FontSection,
		Body:      FontBody,
		Compact:   FontCompact,
		Meta:      FontMeta,
		Metric:    FontMetric,
	}
}

// Scaled returns a TypeScale scaled proportionally to the given body size,
// clamped to [MinBodyFont (12), MaxBodyFont (22)] DIPs (0.5 DIP precision) to
// preserve readability and layout balance across the full continuous range.
func (ts TypeScale) Scaled(body float32) TypeScale {
	body = ClampBodyFont(body)
	r := body / FontBody
	return TypeScale{
		PageTitle: FontPageTitle * r,
		Section:   FontSection * r,
		Body:      body,
		Compact:   FontCompact * r,
		Meta:      FontMeta * r,
		Metric:    FontMetric * r,
	}
}

// Mode represents the light or dark surface appearance.
type Mode int

const (
	ModeLight Mode = iota
	ModeDark
)

// IsDark reports whether m is dark mode.
func (m Mode) IsDark() bool { return m == ModeDark }

// Toggle flips between ModeLight and ModeDark.
func (m Mode) Toggle() Mode {
	if m == ModeDark {
		return ModeLight
	}
	return ModeDark
}

// String returns "light" or "dark".
func (m Mode) String() string {
	if m == ModeDark {
		return "dark"
	}
	return "light"
}

// AccentPreset selects an accent palette. AccentZinc is the mandatory
// TinadecOffice Pure Monochrome Zinc default.
type AccentPreset int

const (
	// AccentZinc is the default pure monochrome zinc primary accent:
	// deep zinc (#18181b) on white in Light mode, pure near-white (#fafafa)
	// on deep zinc in Dark mode.
	AccentZinc AccentPreset = iota
	// AccentGraphite is a cool slate-graphite monochrome preset.
	AccentGraphite
	// AccentCobalt is a restrained technical cobalt accent.
	AccentCobalt
	// AccentAmber is a warm editorial amber accent.
	AccentAmber
	// AccentCrimson is an editorial crimson accent.
	AccentCrimson
	// AccentEmerald is the Awesome IWB Emerald brand accent (#10b981 / #059669 / #047857).
	AccentEmerald
)

// AccentPresets returns all supported accent presets in display order.
func AccentPresets() []AccentPreset {
	return []AccentPreset{
		AccentZinc,
		AccentGraphite,
		AccentCobalt,
		AccentAmber,
		AccentCrimson,
		AccentEmerald,
	}
}

// String returns the canonical preset identifier.
func (p AccentPreset) String() string {
	switch p {
	case AccentGraphite:
		return "graphite"
	case AccentCobalt:
		return "cobalt"
	case AccentAmber:
		return "amber"
	case AccentCrimson:
		return "crimson"
	case AccentEmerald:
		return "emerald"
	default:
		return "zinc"
	}
}

// Label returns a human-readable display name for UI switchers.
func (p AccentPreset) Label() string {
	switch p {
	case AccentGraphite:
		return "石墨灰"
	case AccentCobalt:
		return "钴蓝"
	case AccentAmber:
		return "琥珀"
	case AccentCrimson:
		return "绯红"
	case AccentEmerald:
		return "翡翠绿"
	default:
		return "纯黑锌"
	}
}

// CustomAccent specifies an application-injected brand accent palette for Tokens.WithCustomAccent.
type CustomAccent struct {
	Primary  style.Color
	Hover    style.Color
	Pressed  style.Color
	Text     style.Color
	Soft     style.Color
	SoftText style.Color
	Border   style.Color
	Focus    style.Color
}

// Tone identifies semantic emphasis for badges, status dots, and receipts.
type Tone int

const (
	ToneNeutral Tone = iota
	ToneAccent
	ToneSuccess
	ToneWarning
	ToneDanger
	ToneInfo
)

// Tokens holds the complete two-layer TinadecOffice semantic design system:
// surface hierarchy, hairline borders, text contrast ladder, accent states,
// independent status colors, and typography scale.
type Tokens struct {
	Mode            Mode
	Dark            bool
	Preset          AccentPreset
	Vibrancy        bool
	SurfaceMaterial SurfaceMaterial

	// Surface hierarchy: Canvas (window base) -> Rail / Sidebar / Panel (floating islands) ->
	// Raised (controls & inset cards), plus Hover and Selected washes.
	// When Vibrancy is true, Canvas is style.Transparent and island surfaces use tuned translucent alphas.
	Canvas   style.Color
	Rail     style.Color
	Sidebar  style.Color
	Panel    style.Color
	Raised   style.Color
	Hover    style.Color
	Selected style.Color

	// Text contrast ladder (all WCAG 2.2 AA >= 4.5:1 on every surface).
	TextPrimary   style.Color
	TextSecondary style.Color
	TextMuted     style.Color

	// Hairline border hierarchy.
	BorderDefault style.Color
	BorderMuted   style.Color
	BorderCard    style.Color

	// Interactive primary accent (Pure Monochrome Zinc by default).
	Accent         style.Color
	AccentHover    style.Color
	AccentPressed  style.Color
	AccentText     style.Color
	AccentSoft     style.Color
	AccentSoftText style.Color
	AccentBorder   style.Color

	// Explicit semantic status colors, independent of AccentPreset.
	Success     style.Color
	SuccessSoft style.Color
	Warning     style.Color
	WarningSoft style.Color
	Danger      style.Color
	DangerText  style.Color
	DangerSoft  style.Color
	Info        style.Color
	InfoSoft    style.Color

	// Focus ring and scrollbar thumbs.
	FocusRing      style.Color
	Scrollbar      style.Color
	ScrollbarHover style.Color

	// Typography scale.
	Type TypeScale
}

// LightTokens returns the canonical TinadecOffice Light Pure Monochrome Zinc tokens.
func LightTokens() Tokens {
	t := Tokens{
		Mode:   ModeLight,
		Dark:   false,
		Preset: AccentZinc,

		// TinadecOffice Immersive Light: soft cool neutral canvas (#f3f4f6) so crisp white
		// floating islands & tonal cards (#ffffff) lift effortlessly via native GPU soft shadows.
		Canvas:   style.Hex("#f3f4f6"),
		Rail:     style.Hex("#ffffff"),
		Sidebar:  style.Hex("#ffffff"),
		Panel:    style.Hex("#ffffff"),
		Raised:   style.Hex("#f1f2f5"),
		Hover:    style.Hex("#eceef2"),
		Selected: style.Hex("#e7e9ee"),

		// WCAG AA (>= 4.5:1) against Canvas, Panel, Raised, Hover, Selected.
		TextPrimary:   style.Hex("#09090b"),
		TextSecondary: style.Hex("#52525b"),
		TextMuted:     style.Hex("#5c5c66"),

		// Airy whisper borders (used sparingly on interactive controls & focus halos).
		BorderDefault: style.RGBA(9, 9, 11, 0.10),
		BorderMuted:   style.RGBA(9, 9, 11, 0.05),
		BorderCard:    style.RGBA(0, 0, 0, 0.04),

		// Semantic status colors (all >= 4.5:1 on light surfaces & washes;
		// soft washes are pre-blended opaque A=255 over Panel so badges/pills
		// always render with crisp ClearType text even over vibrant canvases).
		Success:     style.Hex("#166534"),
		SuccessSoft: blendOverOpaque(style.RGBA(22, 101, 52, 0.11), style.Hex("#ffffff")),
		Warning:     style.Hex("#854d0e"),
		WarningSoft: blendOverOpaque(style.RGBA(133, 77, 14, 0.11), style.Hex("#ffffff")),
		Danger:      style.Hex("#ad1035"),
		DangerText:  style.Hex("#ffffff"),
		DangerSoft:  blendOverOpaque(style.RGBA(173, 16, 53, 0.10), style.Hex("#ffffff")),
		Info:        style.Hex("#1d4ed8"),
		InfoSoft:    blendOverOpaque(style.RGBA(29, 78, 216, 0.10), style.Hex("#ffffff")),

		Scrollbar:      style.RGBA(24, 24, 27, 0.16),
		ScrollbarHover: style.RGBA(24, 24, 27, 0.30),

		Type: DefaultTypeScale(),
	}
	return t.WithAccent(AccentZinc)
}

// DarkTokens returns the canonical TinadecOffice Dark Pure Monochrome Zinc tokens.
func DarkTokens() Tokens {
	t := Tokens{
		Mode:   ModeDark,
		Dark:   true,
		Preset: AccentZinc,

		// TinadecOffice Immersive Dark: ultra-deep zinc canvas (#09090b), clear tonal step
		// to floating island (#141417), nested raised well (#1c1c21), hover/selected (#222227/#27272a).
		Canvas:   style.Hex("#09090b"),
		Rail:     style.Hex("#141417"),
		Sidebar:  style.Hex("#141417"),
		Panel:    style.Hex("#141417"),
		Raised:   style.Hex("#1c1c21"),
		Hover:    style.Hex("#222227"),
		Selected: style.Hex("#27272a"),

		// WCAG AA (>= 4.5:1) against Canvas, Panel, Raised, Hover, Selected.
		TextPrimary:   style.Hex("#fafafa"),
		TextSecondary: style.Hex("#b8b8c2"),
		TextMuted:     style.Hex("#a3a3ac"),

		// Whisper dark hairlines (<= 0.05 on cards; elevation relies on tonal lift + GPU shadow).
		BorderDefault: style.RGBA(255, 255, 255, 0.09),
		BorderMuted:   style.RGBA(255, 255, 255, 0.06),
		BorderCard:    style.RGBA(255, 255, 255, 0.05),

		// Semantic status colors (all >= 4.5:1 on dark surfaces & washes;
		// soft washes are pre-blended opaque A=255 over Panel so badges/pills
		// always render with crisp ClearType text even over vibrant canvases).
		Success:     style.Hex("#4ade80"),
		SuccessSoft: blendOverOpaque(style.RGBA(74, 222, 128, 0.12), style.Hex("#141417")),
		Warning:     style.Hex("#fbbf24"),
		WarningSoft: blendOverOpaque(style.RGBA(251, 191, 36, 0.12), style.Hex("#141417")),
		Danger:      style.Hex("#fc7d90"),
		DangerText:  style.Hex("#09090b"),
		DangerSoft:  blendOverOpaque(style.RGBA(252, 125, 144, 0.12), style.Hex("#141417")),
		Info:        style.Hex("#60a5fa"),
		InfoSoft:    blendOverOpaque(style.RGBA(96, 165, 250, 0.12), style.Hex("#141417")),

		Scrollbar:      style.RGBA(161, 161, 170, 0.22),
		ScrollbarHover: style.RGBA(161, 161, 170, 0.40),

		Type: DefaultTypeScale(),
	}
	return t.WithAccent(AccentZinc)
}

// TokensFor builds Tokens for the specified appearance mode and accent preset.
func TokensFor(mode Mode, preset AccentPreset) Tokens {
	if mode == ModeDark {
		return DarkTokens().WithAccent(preset)
	}
	return LightTokens().WithAccent(preset)
}

// TokensForWithVibrancy builds Tokens for mode and preset with optional native vibrancy translucency.
func TokensForWithVibrancy(mode Mode, preset AccentPreset, vibrancy bool) Tokens {
	return TokensFor(mode, preset).WithVibrancy(vibrancy)
}

// EmeraldTokens returns Tokens configured with the Awesome IWB Emerald brand accent
// (#10b981 / #059669 / #047857) for the given appearance mode.
func EmeraldTokens(mode Mode) Tokens {
	return TokensFor(mode, AccentEmerald)
}

// EmeraldTokensWithVibrancy returns Emerald brand Tokens with optional native vibrancy translucency.
func EmeraldTokensWithVibrancy(mode Mode, vibrancy bool) Tokens {
	return TokensFor(mode, AccentEmerald).WithVibrancy(vibrancy)
}

// WithSurfaceMaterial returns a copy of t configured with the requested
// in-window element SurfaceMaterial (None, Frosted, or LiquidGlass).
func (t Tokens) WithSurfaceMaterial(m SurfaceMaterial) Tokens {
	t.SurfaceMaterial = m
	return t
}

// WithVibrancy returns a copy of t configured for native backdrop vibrancy (true)
// or opaque fallback surfaces (false).
//
// When enabled is true, Canvas becomes style.Transparent so native Acrylic/Mica
// blur shines cleanly through the titlebar, outer window margins, and gaps
// around floating islands, while every text-bearing island & control surface
// (Rail, Sidebar, Panel, Raised, Hover, Selected) stays 100% opaque (A = 255).
// Keeping text-bearing surfaces opaque allows MyGo's painter to mark them as
// opaque backgrounds (activating Windows DirectWrite ClearType subpixel
// antialiasing) and completely eliminates hollow/double-edged alpha-fringe
// artifacts on dark & CJK text over DirectComposition / CapturePage surfaces.
func (t Tokens) WithVibrancy(enabled bool) Tokens {
	t.Vibrancy = enabled
	if t.Dark {
		if enabled {
			t.Canvas = style.Transparent
		} else {
			t.Canvas = style.Hex("#09090b")
		}
		t.Rail = style.Hex("#141417")
		t.Sidebar = style.Hex("#141417")
		t.Panel = style.Hex("#141417")
		t.Raised = style.Hex("#1c1c21")
		t.Hover = style.Hex("#222227")
		t.Selected = style.Hex("#27272a")
		t.BorderDefault = style.RGBA(255, 255, 255, 0.09)
		t.BorderMuted = style.RGBA(255, 255, 255, 0.06)
		t.BorderCard = style.RGBA(255, 255, 255, 0.05)
	} else {
		if enabled {
			t.Canvas = style.Transparent
		} else {
			t.Canvas = style.Hex("#f3f4f6")
		}
		t.Rail = style.Hex("#ffffff")
		t.Sidebar = style.Hex("#ffffff")
		t.Panel = style.Hex("#ffffff")
		t.Raised = style.Hex("#f1f2f5")
		t.Hover = style.Hex("#eceef2")
		t.Selected = style.Hex("#e7e9ee")
		t.BorderDefault = style.RGBA(9, 9, 11, 0.10)
		t.BorderMuted = style.RGBA(9, 9, 11, 0.05)
		t.BorderCard = style.RGBA(0, 0, 0, 0.04)
	}
	return t
}

// WithCustomAccent injects a custom brand accent palette onto t while preserving
// surface hierarchy, vibrancy, and independent semantic status colors.
func (t Tokens) WithCustomAccent(accent CustomAccent) Tokens {
	if accent.Primary.A != 0 {
		t.Accent = accent.Primary
		// Ensure Accent-tinted controls (badges, CTA shadows, active pills) use the
		// custom chromatic accent instead of monochrome zinc fallback branches.
		if t.Preset == AccentZinc {
			t.Preset = AccentEmerald
		}
	}
	if accent.Hover.A != 0 {
		t.AccentHover = accent.Hover
	}
	if accent.Pressed.A != 0 {
		t.AccentPressed = accent.Pressed
	}
	if accent.Text.A != 0 {
		t.AccentText = accent.Text
	}
	basePanel := t.opaquePanelBase()
	if accent.Soft.A != 0 {
		t.AccentSoft = blendOverOpaque(accent.Soft, basePanel)
	} else if t.Accent.A != 0 {
		if t.Dark {
			t.AccentSoft = blendOverOpaque(t.Accent.Alpha(0.14), basePanel)
		} else {
			t.AccentSoft = blendOverOpaque(t.Accent.Alpha(0.10), basePanel)
		}
	}
	if accent.SoftText.A != 0 {
		t.AccentSoftText = accent.SoftText
	} else {
		t.AccentSoftText = t.Accent
	}
	if accent.Border.A != 0 {
		t.AccentBorder = accent.Border
	} else if t.Accent.A != 0 {
		t.AccentBorder = t.Accent.Alpha(0.28)
	}
	if accent.Focus.A != 0 {
		t.FocusRing = accent.Focus
	} else if t.Accent.A != 0 {
		t.FocusRing = t.Accent.Alpha(0.45)
	}
	return t
}

// WithSeedAccent calibrates an extracted app brand seed color for t.Mode (Light
// or Dark) with WCAG AA (>= 4.5:1) foreground contrast and 100% opaque (A=255)
// AccentSoft backing, returning a scoped Tokens copy without mutating global chrome.
func (t Tokens) WithSeedAccent(seed style.Color) Tokens {
	if seed.A == 0 {
		return t
	}
	return t.WithCustomAccent(DeriveSeedAccent(seed, t.Mode))
}

// WithAccent returns a copy of t with its accent tokens configured for preset.
// Semantic status colors (Success, Warning, Danger, Info) stay invariant.
func (t Tokens) WithAccent(preset AccentPreset) Tokens {
	t.Preset = preset
	basePanel := t.opaquePanelBase()
	if preset == AccentEmerald {
		t.Accent = style.Hex("#10b981")
		t.AccentHover = style.Hex("#059669")
		t.AccentPressed = style.Hex("#047857")
		t.AccentText = style.Hex("#ffffff")
		if t.Dark {
			t.AccentSoft = blendOverOpaque(style.RGBA(16, 185, 129, 0.14), basePanel)
			t.AccentSoftText = style.Hex("#34d399")
			t.AccentBorder = style.RGBA(16, 185, 129, 0.30)
		} else {
			t.AccentSoft = style.Hex("#ecfdf5")
			t.AccentSoftText = style.Hex("#047857")
			t.AccentBorder = style.RGBA(16, 185, 129, 0.28)
		}
		t.FocusRing = style.RGBA(16, 185, 129, 0.45)
		return t
	}

	if t.Dark {
		switch preset {
		case AccentGraphite:
			t.Accent = style.Hex("#e2e8f0")
			t.AccentHover = style.Hex("#cbd5e1")
			t.AccentPressed = style.Hex("#f8fafc")
			t.AccentText = style.Hex("#09090b")
		case AccentCobalt:
			t.Accent = style.Hex("#60a5fa")
			t.AccentHover = style.Hex("#93c5fd")
			t.AccentPressed = style.Hex("#3b82f6")
			t.AccentText = style.Hex("#09090b")
		case AccentAmber:
			t.Accent = style.Hex("#fbbf24")
			t.AccentHover = style.Hex("#fcd34d")
			t.AccentPressed = style.Hex("#f59e0b")
			t.AccentText = style.Hex("#09090b")
		case AccentCrimson:
			t.Accent = style.Hex("#fb7185")
			t.AccentHover = style.Hex("#fda4af")
			t.AccentPressed = style.Hex("#f43f5e")
			t.AccentText = style.Hex("#09090b")
		default:
			t.Preset = AccentZinc
			t.Accent = style.Hex("#fafafa")
			t.AccentHover = style.Hex("#e4e4e7")
			t.AccentPressed = style.Hex("#ffffff")
			t.AccentText = style.Hex("#09090b")
		}
		t.AccentSoft = blendOverOpaque(t.Accent.Alpha(0.11), basePanel)
		t.AccentSoftText = t.Accent
		t.AccentBorder = t.Accent.Alpha(0.28)
		t.FocusRing = t.Accent.Alpha(0.45)
		return t
	}

	switch preset {
	case AccentGraphite:
		t.Accent = style.Hex("#334155")
		t.AccentHover = style.Hex("#1e293b")
		t.AccentPressed = style.Hex("#0f172a")
		t.AccentText = style.Hex("#ffffff")
	case AccentCobalt:
		t.Accent = style.Hex("#1d4ed8")
		t.AccentHover = style.Hex("#1e40af")
		t.AccentPressed = style.Hex("#1e3a8a")
		t.AccentText = style.Hex("#ffffff")
	case AccentAmber:
		t.Accent = style.Hex("#92400e")
		t.AccentHover = style.Hex("#78350f")
		t.AccentPressed = style.Hex("#451a03")
		t.AccentText = style.Hex("#ffffff")
	case AccentCrimson:
		t.Accent = style.Hex("#be123c")
		t.AccentHover = style.Hex("#9f1239")
		t.AccentPressed = style.Hex("#881337")
		t.AccentText = style.Hex("#ffffff")
	default:
		t.Preset = AccentZinc
		t.Accent = style.Hex("#18181b")
		t.AccentHover = style.Hex("#27272a")
		t.AccentPressed = style.Hex("#09090b")
		t.AccentText = style.Hex("#ffffff")
	}
	t.AccentSoft = blendOverOpaque(t.Accent.Alpha(0.08), basePanel)
	t.AccentSoftText = t.Accent
	t.AccentBorder = t.Accent.Alpha(0.24)
	t.FocusRing = t.Accent.Alpha(0.42)
	return t
}

// WithBodyFont returns a copy of t with its semantic TypeScale proportionally
// scaled to body DIPs (clamped to [12, 22] with 0.5 precision, default 15 when <= 0).
func (t Tokens) WithBodyFont(body float32) Tokens {
	t.Type = DefaultTypeScale().Scaled(body)
	return t
}

// FontScale returns the ratio of t.Type.Body relative to the default FontBody (15 DIP).
// At the default Standard size (15 DIP) this returns 1.0.
func (t Tokens) FontScale() float32 {
	if t.Type.Body <= 0 {
		return 1
	}
	return t.Type.Body / FontBody
}

// ScaledHeight scales a baseline control height, icon size, or vertical metric
// smoothly with t.FontScale(), rounded to whole DIPs so controls never clip or
// overlap across the full continuous [12, 22] DIP typography range.
func (t Tokens) ScaledHeight(base float32) float32 {
	if base <= 0 {
		return 0
	}
	scale := t.FontScale()
	if scale < 0.78 {
		scale = 0.78
	}
	return float32(math.Round(float64(base * scale)))
}

// AccentInk returns a high-contrast foreground color intended for text and icons
// placed on AccentSoft washes (e.g. #047857 in Light Emerald, #34d399 in Dark Emerald).
func (t Tokens) AccentInk() style.Color {
	if t.AccentSoftText.A != 0 {
		return t.AccentSoftText
	}
	return t.Accent
}

// ControlSurface returns a crisp 100% opaque (A = 255) surface fill for
// interactive controls (search inputs, active neutral tab pills) so text inside
// controls always renders razor-sharp on both opaque and vibrant canvases.
func (t Tokens) ControlSurface() style.Color {
	if t.Dark {
		if t.Raised.A == 255 {
			return t.Raised
		}
		return style.Hex("#1c1c21")
	}
	if t.Panel.A == 255 {
		return t.Panel
	}
	return style.Hex("#ffffff")
}

// RailSurface returns Rail if non-transparent, falling back to Panel.
func (t Tokens) RailSurface() style.Color {
	if t.Rail.A != 0 {
		return t.Rail
	}
	return t.Panel
}

// SidebarSurface returns Sidebar if non-transparent, falling back to Panel.
func (t Tokens) SidebarSurface() style.Color {
	if t.Sidebar.A != 0 {
		return t.Sidebar
	}
	return t.Panel
}

// AccentTint returns the current accent at alpha opacity for subtle washes.
func (t Tokens) AccentTint(alpha float32) style.Color {
	return t.Accent.Alpha(alpha)
}

// StatusWash returns a subtle translucent background wash derived from c.
func (t Tokens) StatusWash(c style.Color) style.Color {
	if t.Dark {
		return c.Alpha(0.14)
	}
	return c.Alpha(0.11)
}

// ToneColors resolves foreground, soft wash fill, and hairline border for a semantic Tone.
func (t Tokens) ToneColors(tone Tone) (fg, bg, border style.Color) {
	switch tone {
	case ToneAccent:
		return t.AccentInk(), t.AccentSoft, t.AccentBorder
	case ToneSuccess:
		return t.Success, t.SuccessSoft, t.Success.Alpha(0.28)
	case ToneWarning:
		return t.Warning, t.WarningSoft, t.Warning.Alpha(0.28)
	case ToneDanger:
		return t.Danger, t.DangerSoft, t.Danger.Alpha(0.28)
	case ToneInfo:
		return t.Info, t.InfoSoft, t.Info.Alpha(0.28)
	default:
		return t.TextSecondary, t.Raised, t.BorderMuted
	}
}

// SurfaceFill returns Raised when elevated is true, otherwise Panel.
func (t Tokens) SurfaceFill(elevated bool) style.Color {
	if elevated {
		return t.Raised
	}
	return t.Panel
}

// SelectedCardSurface returns the 100% opaque (A = 255) composite fill for a
// selected floating card (StoreCard, ResourceRow, FeedCard) sitting on the
// immersive Canvas, guaranteeing crisp ClearType text and zero alpha fringing
// in both Opaque and Vibrancy modes.
func (t Tokens) SelectedCardSurface() style.Color {
	tint := t.AccentSoft
	if t.Preset == AccentZinc {
		tint = t.Selected
	}
	return blendOverOpaque(tint, t.opaquePanelBase())
}

func (t Tokens) opaquePanelBase() style.Color {
	if t.Panel.A == 255 {
		return t.Panel
	}
	if t.Dark {
		return style.Hex("#141417")
	}
	return style.Hex("#ffffff")
}

// blendOverOpaque composites straight-alpha fg over an opaque bg color and
// returns a 100% opaque (A = 255) sRGB color.
func blendOverOpaque(fg, bg style.Color) style.Color {
	if fg.A == 255 {
		return fg
	}
	if fg.A == 0 {
		return style.RGB(bg.R, bg.G, bg.B)
	}
	a := float64(fg.A) / 255.0
	mix := func(f, b uint8) uint8 {
		v := float64(f)*a + float64(b)*(1.0-a)
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v + 0.5)
	}
	return style.RGB(mix(fg.R, bg.R), mix(fg.G, bg.G), mix(fg.B, bg.B))
}

// ContrastRatio computes the WCAG 2.2 relative-luminance contrast ratio
// between two opaque sRGB colors (range [1, 21]).
func ContrastRatio(a, b style.Color) float64 {
	la, lb := relativeLuminance(a), relativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func relativeLuminance(c style.Color) float64 {
	ch := func(v uint8) float64 {
		s := float64(v) / 255.0
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
}
