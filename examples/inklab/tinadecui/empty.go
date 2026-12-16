package tinadecui

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// EmptyStateProps configures EmptyState.
type EmptyStateProps struct {
	Icon        *ui.SVG
	Title       string
	Description string
	ActionLabel string
	OnAction    func()
}

// EmptyState renders a calm centered borderless empty placeholder floating on
// crisp Panel fill with soft GPU elevation shadow.
func EmptyState(c *ui.Context, props EmptyStateProps) ui.Element {
	t := CurrentTokens(c)
	el := ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Padding(Space(8), Space(6)),
		style.Gap(Space(2)),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Radius(RadiusCard),
		style.Background(t.Panel),
		ui.Animate(&MotionColors),
	))
	applyCardElevation(el, t, false, false)

	return el.Children(func() {
		if props.Icon != nil {
			wellSz := t.ScaledHeight(44)
			iconSz := t.ScaledHeight(20)
			ui.Box().
				Style(style.Of(
					style.Size(wellSz),
					style.Radius(RadiusControlMD),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Background(t.Raised),
				)).
				Children(func() {
					ui.Icon(props.Icon).Style(style.Of(
						style.Size(iconSz),
						style.TextColor(t.TextSecondary),
					))
				})
			ui.Box().Style(style.Height(Space(1)))
		}
		if props.Title != "" {
			ui.Text(props.Title).Style(style.Of(
				style.FontSize(t.Type.Section),
				style.FontWeight(style.Semibold),
				style.TextColor(t.TextPrimary),
				style.TextAlign(style.Center),
			))
		}
		if props.Description != "" {
			ui.Text(props.Description).Style(style.Of(
				style.FontSize(t.Type.Body),
				style.LineHeight(1.45),
				style.TextColor(t.TextMuted),
				style.TextAlign(style.Center),
				style.MaxWidth(t.ScaledHeight(380)),
				style.MaxLines(3),
			))
		}
		if props.ActionLabel != "" && props.OnAction != nil {
			ui.Box().Style(style.Height(Space(2)))
			Button(c, props.ActionLabel, ButtonPrimary, props.OnAction)
		}
	})
}
