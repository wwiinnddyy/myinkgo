package tinadecui

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// motionMicroInteractive transitions colors, elevation shadows, and tactile
// pose (hover lift / press scale) with SpringMicro.
var motionMicroInteractive = ui.Transition{
	Animation: SpringMicro,
	Colors:    true,
	Shadow:    true,
	Pose:      true,
}

// ButtonVariant selects the visual emphasis of Button.
type ButtonVariant int

const (
	ButtonPrimary ButtonVariant = iota
	ButtonSecondary
	ButtonGhost
	ButtonOutline
	ButtonDanger
)

// ButtonSize selects the vertical height and horizontal padding of ButtonWith.
type ButtonSize int

const (
	SizeMD ButtonSize = iota
	SizeSM
	SizeLG
)

// ButtonOptions configures ButtonWith.
type ButtonOptions struct {
	Variant   ButtonVariant
	Size      ButtonSize
	Icon      *ui.SVG
	Disabled  bool
	Loading   bool
	FullWidth bool
	Tooltip   string
	OnClick   func()
}

// Button renders a standard-height Tinadec button with the given variant and click handler.
func Button(c *ui.Context, label string, variant ButtonVariant, onClick func()) ui.Element {
	return ButtonWith(c, label, ButtonOptions{
		Variant: variant,
		Size:    SizeMD,
		OnClick: onClick,
	})
}

// ButtonWith renders a Tinadec button with full variant, size, icon, and state control.
func ButtonWith(c *ui.Context, label string, opts ButtonOptions) ui.Element {
	t := CurrentTokens(c)

	height := t.ScaledHeight(HeightMD + 2)
	padX := t.ScaledHeight(Space(3) + 2)
	fontSize := t.Type.Body
	iconSize := t.ScaledHeight(15)
	switch opts.Size {
	case SizeSM:
		height = t.ScaledHeight(HeightSM + 1)
		padX = t.ScaledHeight(Space(2) + 4)
		fontSize = t.Type.Compact
		iconSize = t.ScaledHeight(14)
	case SizeLG:
		height = t.ScaledHeight(HeightLG + 2)
		padX = t.ScaledHeight(Space(4) + 2)
		fontSize = t.Type.Body
		iconSize = t.ScaledHeight(16)
	}

	var bg, hoverBG, pressedBG, fg style.Color
	switch opts.Variant {
	case ButtonPrimary:
		bg, hoverBG, pressedBG, fg = t.Accent, t.AccentHover, t.AccentPressed, t.AccentText
	case ButtonSecondary:
		bg, hoverBG, pressedBG, fg = t.Raised, t.Hover, t.Selected, t.TextPrimary
	case ButtonOutline:
		bg, hoverBG, pressedBG, fg = t.Raised, t.Hover, t.Selected, t.TextPrimary
	case ButtonGhost:
		bg, hoverBG, pressedBG, fg = style.Transparent, t.Hover, t.Selected, t.TextSecondary
	case ButtonDanger:
		bg, hoverBG, pressedBG, fg = t.Danger, t.Danger.Alpha(0.88), t.Danger.Alpha(0.76), t.DangerText
	default:
		bg, hoverBG, pressedBG, fg = t.Accent, t.AccentHover, t.AccentPressed, t.AccentText
	}

	attrs := []style.Attr{
		style.MinHeight(height),
		style.Padding(t.ScaledHeight(4), padX),
		style.Radius(RadiusControl),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Gap(Space(1) + 2),
		style.NoShrink(true),
		style.TextColor(fg),
		ui.Animate(&motionMicroInteractive),
	}
	if bg.A != 0 {
		attrs = append(attrs, style.Background(bg))
	}
	if opts.FullWidth {
		attrs = append(attrs, style.Width(style.Fill))
	}

	var hoverShadow *style.BoxShadow
	switch opts.Variant {
	case ButtonPrimary:
		if t.Preset != AccentZinc {
			attrs = append(attrs, style.Shadow(style.BoxShadow{Y: 2, Blur: 6, Color: t.Accent.Alpha(0.22)}))
			s := style.BoxShadow{Y: 3, Blur: 10, Color: t.Accent.Alpha(0.28)}
			hoverShadow = &s
		} else {
			attrs = append(attrs, style.Shadow(style.BoxShadow{Y: 1, Blur: 2, Color: style.RGBA(0, 0, 0, 0.12)}))
			s := style.BoxShadow{Y: 2, Blur: 6, Color: style.RGBA(0, 0, 0, 0.16)}
			hoverShadow = &s
		}
	case ButtonOutline:
		attrs = append(attrs, style.Shadow(style.BoxShadow{Spread: 1, Color: t.BorderDefault, Inset: true}))
	case ButtonDanger:
		attrs = append(attrs, style.Shadow(style.BoxShadow{Y: 1, Blur: 2, Color: style.RGBA(0, 0, 0, 0.12)}))
		s := style.BoxShadow{Y: 2, Blur: 6, Color: t.Danger.Alpha(0.24)}
		hoverShadow = &s
	}

	interactive := !opts.Disabled && !opts.Loading
	if interactive {
		attrs = append(attrs, style.Cursor(style.CursorPointer))
		hoverAttrs := []style.Attr{style.Background(hoverBG)}
		pressedAttrs := []style.Attr{
			style.Background(pressedBG),
			style.Origin(0.5, 0.5),
			style.Scale(0.97),
		}
		if opts.Variant == ButtonGhost {
			hoverAttrs = append(hoverAttrs, style.TextColor(t.TextPrimary))
			pressedAttrs = append(pressedAttrs, style.TextColor(t.TextPrimary))
		}
		if hoverShadow != nil {
			hoverAttrs = append(hoverAttrs, style.Shadow(*hoverShadow))
		}
		attrs = append(attrs, style.Hover(hoverAttrs...), style.Pressed(pressedAttrs...))
	} else {
		attrs = append(attrs, style.Opacity(0.55))
	}

	el := ui.Row().Style(attrs...)

	if opts.Tooltip != "" {
		el.Tooltip(opts.Tooltip)
	}

	displayLabel := label
	if opts.Loading {
		displayLabel = label + "…"
	}

	el.Children(func() {
		if opts.Icon != nil {
			ui.Icon(opts.Icon).Style(style.Of(
				style.Size(iconSize),
				style.NoShrink(true),
			))
		}
		if displayLabel != "" {
			ui.Text(displayLabel).Style(style.Of(
				style.FontSize(fontSize),
				style.FontWeight(style.Medium),
				style.MaxLines(1),
			))
		}
	})

	if label != "" {
		el.Label(label)
	}
	if interactive && opts.OnClick != nil {
		el.Focusable().Role(ui.RoleButton).OnClick(opts.OnClick)
	} else if opts.OnClick != nil {
		el.Role(ui.RoleButton).Disabled(true)
	}
	return el
}

// IconButton renders a compact square ghost icon button (scaling smoothly with
// typography) with Oklab hover wash, tactile press scale, and tooltip.
func IconButton(c *ui.Context, icon *ui.SVG, tip string, onClick func()) ui.Element {
	t := CurrentTokens(c)
	btnSize := t.ScaledHeight(30)
	iconSize := t.ScaledHeight(16)
	el := ui.Box().Style(style.Of(
		style.Size(btnSize),
		style.Radius(RadiusControl),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Cursor(style.CursorPointer),
		style.NoShrink(true),
		style.TextColor(t.TextSecondary),
		ui.Animate(&motionMicroInteractive),
		style.Hover(
			style.Background(t.Hover),
			style.TextColor(t.TextPrimary),
		),
		style.Pressed(
			style.Background(t.Selected),
			style.TextColor(t.TextPrimary),
			style.Origin(0.5, 0.5),
			style.Scale(0.92),
		),
	))

	el.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(style.Size(iconSize))
		}
	})
	if tip != "" {
		el.Tooltip(tip).Label(tip)
	}
	if onClick != nil {
		el.Focusable().Role(ui.RoleButton).OnClick(onClick)
	}
	return el
}
