package tinadecui

import (
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Motion presets derived from TinadecOffice's restrained GPU physics motion budget.
var (
	// MotionColors transitions element background, border colors, and elevation
	// shadows in Oklab space on hover/selection/theme changes.
	MotionColors = ui.Transition{
		Animation: SpringMicro,
		Colors:    true,
		Shadow:    true,
	}

	// MotionFade cross-fades opacity inside a fixed container.
	MotionFade = ui.Transition{
		Animation: SpringStage,
		Opacity:   true,
	}

	// MotionEnter subtly lifts entering cards or rows.
	MotionEnter = ui.Transition{
		Animation: SpringSnappy,
		Opacity:   true,
		Pose:      true,
	}

	// MotionSlide animates width/position changes for collapsible panes.
	MotionSlide = ui.Transition{
		Animation: SpringPanel,
		Size:      true,
		Position:  true,
	}
)

var (
	themeMu    sync.RWMutex
	themeStore = map[*ui.Context]Tokens{}
)

// ToUITheme maps Tinadec Tokens onto MyGo's native ui.Theme so stock MyGo
// widgets (TextInput, SearchField, Scroll, Switch, etc.) automatically inherit
// TinadecOffice Pure Monochrome Zinc visuals.
func (t Tokens) ToUITheme() *ui.Theme {
	th := ui.LightTheme()
	if t.Dark {
		th = ui.DarkTheme()
	}
	th.Dark = t.Dark
	if t.Vibrancy {
		th.Background = t.Panel
	} else {
		th.Background = t.Canvas
	}
	th.Surface = t.Raised
	th.SurfaceHover = t.Hover
	th.SurfacePressed = t.Selected
	th.Border = t.BorderMuted
	th.Text = t.TextPrimary
	th.TextMuted = t.TextSecondary
	th.Accent = t.Accent
	th.AccentHover = t.AccentHover
	th.AccentPressed = t.AccentPressed
	th.AccentText = t.AccentText
	th.Danger = t.Danger
	th.Warning = t.Warning
	th.Success = t.Success
	th.Selection = t.AccentSoft
	th.Focus = t.FocusRing
	th.FocusRingWidth = 2
	th.FocusRingOffset = 1
	th.Inverse = t.Accent
	th.InverseText = t.AccentText
	th.Scrollbar = t.Scrollbar
	th.ScrollbarWidth = 6
	th.Radius = RadiusControl
	th.Spacing = Unit
	fontSize := t.Type.Body
	if fontSize <= 0 {
		fontSize = FontBody
	}
	th.FontSize = fontSize
	return th
}

// ApplyTheme binds Tokens onto c so both native github.com/egoist/mygo/ui
// widgets and tinadecui components render with the exact Tinadec visual system.
// When t.Vibrancy is true, it also configures c.Root().Background(ui.Transparent)
// so native Acrylic/Mica/Sidebar blur shows through the transparent canvas.
func ApplyTheme(c *ui.Context, t Tokens) {
	if c == nil {
		return
	}
	if !t.Vibrancy && t.Canvas.A == 0 && t.Panel.A == 0 {
		t = LightTokens()
	}
	if t.Type.Body <= 0 {
		t.Type = DefaultTypeScale()
	}
	c.SetTheme(t.ToUITheme())
	if t.Vibrancy {
		c.Root().Style(style.Of(style.Background(style.Transparent)))
	}
	themeMu.Lock()
	themeStore[c] = t
	themeMu.Unlock()
}

// WithScopedTokens temporarily applies tok to c for the execution of fn and
// unconditionally restores the previous Tokens, ui.Theme, and root background
// upon return. Because MyGo's c.SetTheme mutates c.Root().Background to
// t.Background, WithScopedTokens explicitly preserves the outer vibrancy/canvas
// root background so per-app dynamic accent theming on Store cards and detail
// pages never obscures native Acrylic/Mica window vibrancy.
func WithScopedTokens(c *ui.Context, tok Tokens, fn func()) {
	if fn == nil {
		return
	}
	if c == nil {
		fn()
		return
	}
	themeMu.RLock()
	prevTok, hadPrev := themeStore[c]
	themeMu.RUnlock()
	prevUITheme := c.Theme()

	if tok.Type.Body <= 0 {
		if hadPrev && prevTok.Type.Body > 0 {
			tok.Type = prevTok.Type
		} else {
			tok.Type = DefaultTypeScale()
		}
	}

	c.SetTheme(tok.ToUITheme())
	if (hadPrev && prevTok.Vibrancy) || tok.Vibrancy {
		c.Root().Style(style.Of(style.Background(style.Transparent)))
	}
	themeMu.Lock()
	themeStore[c] = tok
	themeMu.Unlock()

	defer func() {
		if prevUITheme != nil {
			c.SetTheme(prevUITheme)
		}
		if hadPrev && prevTok.Vibrancy {
			c.Root().Style(style.Of(style.Background(style.Transparent)))
		}
		themeMu.Lock()
		if hadPrev {
			themeStore[c] = prevTok
		} else {
			delete(themeStore, c)
		}
		themeMu.Unlock()
	}()

	fn()
}

// ReleaseTheme removes any cached Tokens associated with c.
func ReleaseTheme(c *ui.Context) {
	if c == nil {
		return
	}
	themeMu.Lock()
	delete(themeStore, c)
	themeMu.Unlock()
}

// CurrentTokens returns the Tokens applied to c via ApplyTheme, falling back to
// LightTokens or DarkTokens matching c.Theme().Dark if ApplyTheme was not called.
func CurrentTokens(c *ui.Context) Tokens {
	if c != nil {
		themeMu.RLock()
		tok, ok := themeStore[c]
		themeMu.RUnlock()
		if ok {
			if th := c.Theme(); th == nil || th.Dark == tok.Dark {
				return tok
			}
		}
		if th := c.Theme(); th != nil && th.Dark {
			return DarkTokens()
		}
	}
	return LightTokens()
}
