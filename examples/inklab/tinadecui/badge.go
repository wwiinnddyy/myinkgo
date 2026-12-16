package tinadecui

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// StatusDot renders a 6px semantic indicator dot wrapped in a subtle 10px halo.
// Always pair StatusDot with explicit text; never rely on color alone.
func StatusDot(c *ui.Context, tone Tone) ui.Element {
	t := CurrentTokens(c)
	fg, _, _ := t.ToneColors(tone)
	if tone == ToneNeutral {
		fg = t.TextMuted
	}
	return ui.Box().
		Style(style.Of(
			style.Size(10),
			style.Radius(5),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.NoShrink(true),
			style.Background(fg.Alpha(0.18)),
		)).
		Children(func() {
			ui.Box().Style(style.Of(
				style.Size(6),
				style.Radius(3),
				style.Background(fg),
			))
		})
}

// Badge renders a compact single-line semantic status pill using a gentle
// borderless tonal wash that scales cleanly across all font presets.
func Badge(c *ui.Context, text string, tone Tone) ui.Element {
	t := CurrentTokens(c)
	fg, bg, _ := t.ToneColors(tone)
	dotSize := max(float32(5), t.ScaledHeight(5))
	return ui.Row().
		Style(style.Of(
			style.MinHeight(t.ScaledHeight(22)),
			style.Padding(t.ScaledHeight(2), t.ScaledHeight(Space(2))),
			style.Radius(RadiusPill),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Gap(4),
			style.NoShrink(true),
			style.Background(bg),
		)).
		Children(func() {
			if tone == ToneSuccess || tone == ToneWarning || tone == ToneDanger {
				ui.Box().Style(style.Of(
					style.Size(dotSize),
					style.Radius(dotSize/2),
					style.Background(fg),
					style.NoShrink(true),
				))
			}
			ui.Text(text).Style(style.Of(
				style.FontSize(t.Type.Meta),
				style.FontWeight(style.Medium),
				style.TextColor(fg),
				style.MaxLines(1),
			))
		})
}

// CountBadge renders a quiet borderless numeric count pill for sidebar rows and tabs.
func CountBadge(c *ui.Context, count int) ui.Element {
	t := CurrentTokens(c)
	return ui.Box().
		Style(style.Of(
			style.MinHeight(t.ScaledHeight(20)),
			style.MinWidth(t.ScaledHeight(22)),
			style.Padding(t.ScaledHeight(1), t.ScaledHeight(6)),
			style.Radius(RadiusPill),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.NoShrink(true),
			style.Background(t.Raised),
		)).
		Children(func() {
			ui.Text(itoa(count)).
				Style(style.Of(
					style.FontSize(t.Type.Meta),
					style.FontWeight(style.Medium),
					style.TextColor(t.TextSecondary),
					style.MaxLines(1),
				)).
				ContentTransition(ui.ContentTransition{Numeric: true, Animation: SpringSnappy})
		})
}

// TagPill renders a borderless filterable or display topic tag pill. When active
// is true, it switches to the primary Accent face with AccentText and soft shadow.
func TagPill(c *ui.Context, text string, active bool, onClick func()) ui.Element {
	t := CurrentTokens(c)
	bg := t.Raised
	fg := t.TextSecondary
	if active {
		bg = t.Accent
		fg = t.AccentText
	}

	attrs := []style.Attr{
		style.MinHeight(t.ScaledHeight(HeightXS + 2)),
		style.Padding(t.ScaledHeight(3), t.ScaledHeight(Space(2)+2)),
		style.Radius(RadiusPill),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.NoShrink(true),
		style.Background(bg),
		style.TextColor(fg),
		ui.Animate(&motionMicroInteractive),
	}

	if active && t.Preset != AccentZinc {
		attrs = append(attrs, style.Shadow(style.BoxShadow{Y: 1, Blur: 4, Color: t.Accent.Alpha(0.22)}))
	}

	if onClick != nil {
		attrs = append(attrs,
			style.Cursor(style.CursorPointer),
			style.Pressed(style.Origin(0.5, 0.5), style.Scale(0.95)),
		)
		if !active {
			attrs = append(attrs, style.Hover(
				style.Background(t.Hover),
				style.TextColor(t.TextPrimary),
			))
		}
	}

	el := ui.Row().Style(attrs...)
	if onClick != nil {
		el.Focusable().Role(ui.RoleButton).Label(text).OnClick(onClick)
	}

	el.Children(func() {
		ui.Text(text).Style(style.Of(
			style.FontSize(t.Type.Meta),
			style.FontWeight(style.Medium),
			style.MaxLines(1),
		))
	})
	return el
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
