package tinadecui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SurfaceMaterial selects the in-window element material effect applied to
// floating islands, navigation chrome, headers, cards, and overlays.
// Independent of the OS window backdrop (Vibrancy) and always respects system
// ReduceTransparency accessibility preferences.
type SurfaceMaterial int

const (
	// SurfaceMaterialNone keeps crisp 100% opaque solid surfaces (default).
	SurfaceMaterialNone SurfaceMaterial = iota
	// SurfaceMaterialFrosted applies restrained translucent frosted glass
	// (backdrop Gaussian blur + calibrated neutral tint + subtle inner rim).
	SurfaceMaterialFrosted
	// SurfaceMaterialLiquidGlass applies MyGo 1.0 Liquid Glass (plugins/glass)
	// with real-time refraction, adaptive clarity, and luminous specular rims.
	SurfaceMaterialLiquidGlass
)

// AllSurfaceMaterials lists in-window surface material modes in UI display order.
var AllSurfaceMaterials = []SurfaceMaterial{
	SurfaceMaterialNone,
	SurfaceMaterialFrosted,
	SurfaceMaterialLiquidGlass,
}

// String returns the canonical persisted identifier for m.
func (m SurfaceMaterial) String() string {
	switch m {
	case SurfaceMaterialFrosted:
		return "frosted"
	case SurfaceMaterialLiquidGlass:
		return "liquid_glass"
	default:
		return "none"
	}
}

// Label returns the localized Chinese UI label for m.
func (m SurfaceMaterial) Label() string {
	switch m {
	case SurfaceMaterialFrosted:
		return "毛玻璃"
	case SurfaceMaterialLiquidGlass:
		return "液态玻璃"
	default:
		return "无效果"
	}
}

// ParseSurfaceMaterial parses a persisted or CLI surface material string,
// defaulting to SurfaceMaterialNone for empty or unrecognized inputs.
func ParseSurfaceMaterial(raw string) SurfaceMaterial {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "frosted", "blur", "acrylic", "translucent":
		return SurfaceMaterialFrosted
	case "liquid_glass", "liquid-glass", "liquidglass", "glass":
		return SurfaceMaterialLiquidGlass
	default:
		return SurfaceMaterialNone
	}
}

// SurfaceRole classifies an in-window surface so frosted and liquid glass
// materials adapt blur radius, tint opacity, clarity, and interactivity by
// visual hierarchy (keeping high-density reading surfaces crisp and legible).
type SurfaceRole uint8

const (
	// SurfaceChrome covers primary navigation & panel islands (NavRail,
	// SubSidebar, InspectorPanel, Focus Island, IslandWith).
	SurfaceChrome SurfaceRole = iota
	// SurfaceHeader covers top floating bars (HeaderBar, studio topbars).
	SurfaceHeader
	// SurfaceCard covers content cards & tonal sections (EditorialAppCard,
	// StoreCard, FeedCard, SectionCard, ResourceRow).
	SurfaceCard
	// SurfaceFloating covers interactive floating overlays & controls
	// (Lightbox chrome/controls, Popover panels, floating action pills).
	SurfaceFloating
)

// frostedSurface is a restrained translucent frosted-glass ui.Material that
// composites a backdrop Gaussian blur (glass.Blur) with a calibrated neutral
// wash and a crisp 1px inner specular rim. When the OS enables Reduce
// Transparency, it falls back cleanly to a 100% opaque surface fill.
type frostedSurface struct {
	blurRadius float32
	tint       style.Color
	rim        style.Color
	fallback   style.Color
}

func (f frostedSurface) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if p.Preferences().ReduceTransparency {
		p.FillRadii(box, radii, f.fallback)
		if f.rim.A != 0 {
			p.InsetShadowRadii(box, radii, 0, 0, 0, 0, 1, f.rim)
		}
		return
	}
	if f.blurRadius > 0 {
		glass.Blur{Radius: f.blurRadius}.PaintMaterial(p, box, radii)
	}
	if f.tint.A != 0 {
		p.FillRadii(box, radii, f.tint)
	}
	if f.rim.A != 0 {
		p.InsetShadowRadii(box, radii, 0, 0, 0, 0, 1, f.rim)
	}
}

func (f frostedSurface) String() string {
	return fmt.Sprintf("frosted(blur=%g)", f.blurRadius)
}

// MaterialFor returns the ui.Material for a surface of the given role under t,
// or nil when t.SurfaceMaterial == SurfaceMaterialNone (preserving solid fills).
func MaterialFor(t Tokens, role SurfaceRole) ui.Material {
	switch t.SurfaceMaterial {
	case SurfaceMaterialFrosted:
		return frostedMaterialFor(t, role)
	case SurfaceMaterialLiquidGlass:
		return liquidGlassMaterialFor(t, role)
	default:
		return nil
	}
}

// ApplySurfaceMaterial attaches the configured SurfaceMaterial for role onto el.
// When t.SurfaceMaterial == SurfaceMaterialNone, el is returned untouched so
// existing solid style.Background fills and tests behave identically.
func ApplySurfaceMaterial(el ui.Element, t Tokens, role SurfaceRole) ui.Element {
	if m := MaterialFor(t, role); m != nil {
		return el.Material(m)
	}
	return el
}

func frostedMaterialFor(t Tokens, role SurfaceRole) ui.Material {
	fallback := t.opaquePanelBase()
	if t.Dark {
		switch role {
		case SurfaceHeader:
			return frostedSurface{
				blurRadius: 14,
				tint:       style.RGBA(20, 20, 24, 0.64),
				rim:        style.RGBA(255, 255, 255, 0.08),
				fallback:   fallback,
			}
		case SurfaceCard:
			return frostedSurface{
				blurRadius: 10,
				tint:       style.RGBA(24, 24, 29, 0.84),
				rim:        style.RGBA(255, 255, 255, 0.07),
				fallback:   fallback,
			}
		case SurfaceFloating:
			return frostedSurface{
				blurRadius: 18,
				tint:       style.RGBA(24, 24, 30, 0.72),
				rim:        style.RGBA(255, 255, 255, 0.14),
				fallback:   fallback,
			}
		default: // SurfaceChrome
			return frostedSurface{
				blurRadius: 18,
				tint:       style.RGBA(20, 20, 24, 0.72),
				rim:        style.RGBA(255, 255, 255, 0.09),
				fallback:   fallback,
			}
		}
	}

	switch role {
	case SurfaceHeader:
		return frostedSurface{
			blurRadius: 14,
			tint:       style.RGBA(255, 255, 255, 0.66),
			rim:        style.RGBA(255, 255, 255, 0.58),
			fallback:   fallback,
		}
	case SurfaceCard:
		return frostedSurface{
			blurRadius: 10,
			tint:       style.RGBA(255, 255, 255, 0.86),
			rim:        style.RGBA(255, 255, 255, 0.52),
			fallback:   fallback,
		}
	case SurfaceFloating:
		return frostedSurface{
			blurRadius: 18,
			tint:       style.RGBA(255, 255, 255, 0.74),
			rim:        style.RGBA(255, 255, 255, 0.68),
			fallback:   fallback,
		}
	default: // SurfaceChrome
		return frostedSurface{
			blurRadius: 18,
			tint:       style.RGBA(255, 255, 255, 0.74),
			rim:        style.RGBA(255, 255, 255, 0.62),
			fallback:   fallback,
		}
	}
}

func liquidGlassMaterialFor(t Tokens, role SurfaceRole) ui.Material {
	if t.Dark {
		switch role {
		case SurfaceHeader:
			return glass.Glass{
				Style:   glass.Regular,
				Tint:    style.RGBA(20, 20, 25, 0.24),
				Clarity: 0.42,
			}
		case SurfaceCard:
			return glass.Glass{
				Style:   glass.Regular,
				Tint:    style.RGBA(22, 22, 28, 0.46),
				Clarity: 0.20,
			}
		case SurfaceFloating:
			return glass.Glass{
				Style:       glass.Regular,
				Tint:        style.RGBA(26, 26, 32, 0.26),
				Interactive: true,
			}
		default: // SurfaceChrome
			return glass.Glass{
				Style:   glass.Regular,
				Tint:    style.RGBA(20, 20, 25, 0.28),
				Clarity: 0.34,
			}
		}
	}

	switch role {
	case SurfaceHeader:
		return glass.Glass{
			Style:   glass.Regular,
			Tint:    style.RGBA(255, 255, 255, 0.24),
			Clarity: 0.42,
		}
	case SurfaceCard:
		return glass.Glass{
			Style:   glass.Regular,
			Tint:    style.RGBA(255, 255, 255, 0.48),
			Clarity: 0.20,
		}
	case SurfaceFloating:
		return glass.Glass{
			Style:       glass.Regular,
			Tint:        style.RGBA(255, 255, 255, 0.26),
			Interactive: true,
		}
	default: // SurfaceChrome
		return glass.Glass{
			Style:   glass.Regular,
			Tint:    style.RGBA(255, 255, 255, 0.28),
			Clarity: 0.34,
		}
	}
}
