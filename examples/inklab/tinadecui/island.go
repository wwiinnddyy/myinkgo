package tinadecui

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// IslandOptions customizes IslandWith containers. Zero fields use Tinadec
// floating-island defaults (RadiusIsland=12, Panel fill, native GPU soft shadows,
// and zero hard border).
type IslandOptions struct {
	Padding    float32
	Gap        float32
	Radius     float32
	Background style.Color
	Border     style.Color
	NoClip     bool
}

// islandElevationAttr returns Tinadec's signature floating-island elevation:
// layered soft GPU drop shadows in Light mode, and a soft dark drop shadow paired
// with a subtle top specular highlight (Inset shadow) in Dark mode.
func islandElevationAttr(t Tokens) style.Attr {
	if t.Dark {
		return style.Shadow(
			style.BoxShadow{X: 0, Y: 2, Blur: 12, Spread: 0, Color: style.RGBA(0, 0, 0, 0.28)},
			style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: style.RGBA(255, 255, 255, 0.06), Inset: true},
		)
	}
	shadows := []style.BoxShadow{
		{X: 0, Y: 1, Blur: 4, Spread: 0, Color: style.RGBA(0, 0, 0, 0.04)},
		{X: 0, Y: 4, Blur: 14, Spread: 0, Color: style.RGBA(0, 0, 0, 0.04)},
	}
	if t.Vibrancy {
		shadows = append(shadows, style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: style.RGBA(255, 255, 255, 0.60), Inset: true})
	}
	return style.Shadow(shadows)
}

// applyIslandElevation applies Tinadec's signature floating-island elevation to el.
func applyIslandElevation(el ui.Element, t Tokens) ui.Element {
	return el.Style(islandElevationAttr(t))
}

// cardElevationAttr returns borderless tonal card elevation over the immersive
// canvas, smoothly deepening on hover and using a soft luminous glow when selected.
func cardElevationAttr(t Tokens, hovered, selected bool) style.Attr {
	if selected {
		if t.Preset != AccentZinc {
			return style.Shadow(
				style.BoxShadow{X: 0, Y: 2, Blur: 10, Spread: 0, Color: t.Accent.Alpha(0.14)},
				style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 1, Color: t.Accent.Alpha(0.24), Inset: true},
			)
		}
		if t.Dark {
			return style.Shadow(
				style.BoxShadow{X: 0, Y: 2, Blur: 10, Spread: 0, Color: style.RGBA(0, 0, 0, 0.34)},
				style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 1, Color: style.RGBA(255, 255, 255, 0.14), Inset: true},
			)
		}
		return style.Shadow(
			style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: style.RGBA(0, 0, 0, 0.07)},
			style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 1, Color: style.RGBA(0, 0, 0, 0.10), Inset: true},
		)
	}
	if hovered {
		if t.Dark {
			return style.Shadow(
				style.BoxShadow{X: 0, Y: 4, Blur: 14, Spread: 0, Color: style.RGBA(0, 0, 0, 0.34)},
				style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: style.RGBA(255, 255, 255, 0.09), Inset: true},
			)
		}
		return style.Shadow(
			style.BoxShadow{X: 0, Y: 2, Blur: 6, Spread: 0, Color: style.RGBA(0, 0, 0, 0.06)},
			style.BoxShadow{X: 0, Y: 8, Blur: 20, Spread: 0, Color: style.RGBA(0, 0, 0, 0.06)},
		)
	}
	if t.Dark {
		return style.Shadow(
			style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: style.RGBA(0, 0, 0, 0.22)},
			style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: style.RGBA(255, 255, 255, 0.05), Inset: true},
		)
	}
	return style.Shadow(
		style.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: style.RGBA(0, 0, 0, 0.04)},
		style.BoxShadow{X: 0, Y: 3, Blur: 10, Spread: 0, Color: style.RGBA(0, 0, 0, 0.035)},
	)
}

// applyCardElevation applies borderless tonal card elevation to el.
func applyCardElevation(el ui.Element, t Tokens, hovered, selected bool) ui.Element {
	return el.Style(cardElevationAttr(t, hovered, selected))
}

// Island renders a Tinadec floating island container: 12px corner radius,
// semantic Panel fill, native GPU soft elevation shadow, and smooth transitions.
func Island(c *ui.Context, body func()) ui.Element {
	return IslandWith(c, IslandOptions{}, body)
}

// IslandWith renders a floating island container with explicit options.
func IslandWith(c *ui.Context, opts IslandOptions, body func()) ui.Element {
	t := CurrentTokens(c)
	radius := opts.Radius
	if radius <= 0 {
		radius = RadiusIsland
	}
	bg := opts.Background
	if bg.A == 0 {
		bg = t.Panel
	}
	attrs := []style.Attr{
		style.Radius(radius),
		style.Background(bg),
		ui.Animate(&MotionColors),
		islandElevationAttr(t),
	}
	if opts.Border.A != 0 {
		attrs = append(attrs, style.BorderWidth(1), style.BorderColor(opts.Border))
	}
	if opts.Padding > 0 {
		attrs = append(attrs, style.Padding(opts.Padding))
	}
	if opts.Gap > 0 {
		attrs = append(attrs, style.Gap(opts.Gap))
	}
	if !opts.NoClip {
		attrs = append(attrs, style.Overflow(style.Clip))
	}
	el := ui.Column().Style(attrs...)
	if opts.Background.A == 0 {
		ApplySurfaceMaterial(el, t, SurfaceChrome)
	}
	if body != nil {
		el.Children(body)
	}
	return el
}

// SectionCard renders a borderless floating content card on the immersive canvas,
// using crisp Panel fill, soft GPU elevation shadow, and an optional header slot.
func SectionCard(c *ui.Context, title, subtitle string, trailing func(), body func()) ui.Element {
	t := CurrentTokens(c)
	card := ui.Column().
		Style(
			style.Width(style.Fill),
			style.Padding(Space(4)),
			style.Gap(Space(3)),
			style.Radius(RadiusCard),
			style.Background(t.Panel),
			ui.Animate(&MotionColors),
			cardElevationAttr(t, false, false),
		)
	ApplySurfaceMaterial(card, t, SurfaceCard)
	return card.
		Children(func() {
			renderSectionHeader(c, t, title, subtitle, trailing)
			if body != nil {
				body()
			}
		})
}

// TonalSection renders a calm, borderless, shadowless tonal grouping block
// intended for nested content inside floating islands such as InspectorPanel.
func TonalSection(c *ui.Context, title, subtitle string, trailing func(), body func()) ui.Element {
	t := CurrentTokens(c)
	return ui.Column().
		Style(
			style.Width(style.Fill),
			style.Padding(Space(3)+2),
			style.Gap(Space(3)),
			style.Radius(RadiusCard),
			style.Background(t.Raised),
			ui.Animate(&MotionColors),
		).
		Children(func() {
			renderSectionHeader(c, t, title, subtitle, trailing)
			if body != nil {
				body()
			}
		})
}

func renderSectionHeader(c *ui.Context, t Tokens, title, subtitle string, trailing func()) {
	if title == "" && subtitle == "" && trailing == nil {
		return
	}
	ui.Row().
		Style(
			style.Width(style.Fill),
			style.Align(style.Center),
			style.Gap(Space(2)),
		).
		Children(func() {
			ui.Column().
				Style(
					style.Grow(1),
					style.MinWidth(0),
					style.Gap(2),
				).
				Children(func() {
					if title != "" {
						ui.Text(title).
							Style(
								style.FontSize(t.Type.Section),
								style.FontWeight(style.Semibold),
								style.TextColor(t.TextPrimary),
								style.MaxLines(1),
							)
					}
					if subtitle != "" {
						ui.Text(subtitle).
							Style(
								style.FontSize(t.Type.Compact),
								style.TextColor(t.TextMuted),
								style.MaxLines(2),
							)
					}
				})
			if trailing != nil {
				trailing()
			}
		})
}

// Divider renders a 1px horizontal hairline divider using BorderMuted.
func Divider(c *ui.Context) ui.Element {
	t := CurrentTokens(c)
	return ui.Box().Style(
		style.Width(style.Fill),
		style.Height(1),
		style.Background(t.BorderMuted),
		style.Shrink(0),
	)
}

// VerticalDivider renders a 1px vertical hairline divider using BorderMuted.
func VerticalDivider(c *ui.Context) ui.Element {
	t := CurrentTokens(c)
	return ui.Box().Style(
		style.Width(1),
		style.Height(style.Fill),
		style.Background(t.BorderMuted),
		style.Shrink(0),
	)
}

// KeyValue renders a compact metadata pair (muted label above primary value).
func KeyValue(c *ui.Context, label, value string) ui.Element {
	t := CurrentTokens(c)
	return ui.Column().
		Style(style.Gap(2)).
		Children(func() {
			ui.Text(label).
				Style(
					style.FontSize(t.Type.Meta),
					style.FontWeight(style.Medium),
					style.TextColor(t.TextMuted),
				)
			ui.Text(value).
				Style(
					style.FontSize(t.Type.Body),
					style.TextColor(t.TextPrimary),
				)
		})
}
