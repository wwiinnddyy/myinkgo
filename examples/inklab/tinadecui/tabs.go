package tinadecui

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// segThumbMatch scopes a SegmentedTabs sliding thumb's Match geometry to a
// specific control's label signature so multiple SegmentedTabs rendered on
// screen simultaneously glide independently.
type segThumbMatch struct {
	sig string
}

// SegmentedTabs renders a Tinadec segmented control bound to *selected.
// It uses MyGo's accessible ui.SegmentedBase (radio group semantics + keyboard
// arrows) styled with Tinadec monochrome zinc track and a Match-morphed sliding
// active thumb driven by SpringSnappy.
func SegmentedTabs(c *ui.Context, selected *int, labels ...string) ui.Element {
	idx := 0
	if selected != nil {
		idx = *selected
	} else {
		selected = &idx
	}
	if len(labels) == 0 {
		return ui.Row()
	}
	if *selected < 0 {
		*selected = 0
	}
	if *selected >= len(labels) {
		*selected = len(labels) - 1
	}
	return segmentedTabs(c, *selected, func(v int) {
		*selected = v
	}, labels...)
}

// SegmentedTabsControlled renders SegmentedTabs using an explicit active index
// and onChange callback (convenient when state is owned by an immutable model).
func SegmentedTabsControlled(c *ui.Context, active int, labels []string, onChange func(int)) ui.Element {
	if len(labels) == 0 {
		return ui.Row()
	}
	if active < 0 {
		active = 0
	}
	if active >= len(labels) {
		active = len(labels) - 1
	}
	return segmentedTabs(c, active, onChange, labels...)
}

func segmentedTabs(c *ui.Context, initial int, onChange func(int), labels ...string) ui.Element {
	t := CurrentTokens(c)
	sig := ui.NewSignal(initial)
	if onChange != nil {
		initialized := false
		ui.Watch(sig.Get, func(v, _ int) {
			if !initialized {
				initialized = true
				return
			}
			onChange(v)
		})
	}

	matchKey := segThumbMatch{sig: strings.Join(labels, "\x00")}
	parts := ui.SegmentedBase(sig)
	track := parts.Group.Style(style.Of(
		style.NoShrink(true),
		style.Align(style.Center),
		style.Padding(2),
		style.Gap(2),
		style.Radius(RadiusControlMD),
		style.Background(t.Raised),
		ui.Animate(&MotionColors),
	))

	thumbBG := t.Accent
	activeFG := t.AccentText
	if t.Preset == AccentZinc {
		thumbBG = t.ControlSurface()
		activeFG = t.TextPrimary
	}

	thumbShadow := style.BoxShadow{Y: 1, Blur: 4, Color: t.Accent.Alpha(0.22)}
	if t.Preset == AccentZinc {
		thumbShadow = style.BoxShadow{Y: 1, Blur: 3, Color: style.RGBA(0, 0, 0, 0.08)}
	}

	track.Children(func() {
		for i, label := range labels {
			idx := i
			seg := parts.Segment().
				Label(label).
				Style(style.Of(
					style.Align(style.Center),
					style.Justify(style.Center),
					style.MinHeight(t.ScaledHeight(HeightSM)),
					style.Padding(t.ScaledHeight(3), t.ScaledHeight(Space(3))),
					style.Radius(RadiusControl),
					style.Cursor(style.CursorPointer),
					style.FontSize(t.Type.Compact),
					style.FontWeight(style.Medium),
					style.TextColor(t.TextSecondary),
					ui.Animate(&motionMicroInteractive),
					style.Hover(
						style.Background(t.Hover),
						style.TextColor(t.TextPrimary),
					),
					style.Pressed(
						style.Origin(0.5, 0.5),
						style.Scale(0.96),
					),
					style.Checked(
						style.Background(style.Transparent),
						style.FontWeight(style.Semibold),
						style.TextColor(activeFG),
					),
				))

			seg.Children(func() {
				ui.Show(func() bool { return sig.Get() == idx }, func() {
					ui.Box().
						Key("seg-thumb-" + itoa(idx)).
						IgnoreInput(true).
						Style(style.Of(
							style.Position(style.Absolute),
							style.Insets(0),
							style.ZIndex(-1),
							style.Radius(RadiusControl),
							style.Background(thumbBG),
							style.Shadow(thumbShadow),
							ui.Animate(&ui.Transition{
								Animation: SpringSnappy,
								Match:     matchKey,
								Colors:    true,
								Shadow:    true,
							}),
						))
				})
				ui.Text(label).Style(style.SingleLine(true))
			})
		}
	})
	return track
}
