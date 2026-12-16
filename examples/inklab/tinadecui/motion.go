package tinadecui

import (
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Physics-based GPU spring animations built on MyGo's native analytical spring
// solver (ui.Smooth / ui.Snappy / ui.Bouncy semantics) with Oklab perceptual
// color interpolation. All motion primitives honor Preferences.ReduceMotion and
// Context.DisableAnimations automatically.
var (
	// SpringPanel drives critically-damped (zero overshoot) panel geometry
	// animations for SubSidebar collapse/expand and InspectorPanel slide-in/out.
	SpringPanel = ui.Animation{
		Spring: ui.SpringOptions{Duration: 300 * time.Millisecond, Bounce: 0},
		Oklab:  true,
	}

	// SpringSnappy drives crisp, lightly buoyant active indicators (NavRail
	// active capsule, SegmentedTabs sliding thumb, NavRow highlight) and
	// interactive feedback.
	SpringSnappy = ui.Animation{
		Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0.14},
		Oklab:  true,
	}

	// SpringMicro drives rapid hover/press Oklab color, shadow, and tactile
	// micro-scale/offset feedback on buttons, cards, rows, and pills.
	SpringMicro = ui.Animation{
		Spring: ui.SpringOptions{Duration: 140 * time.Millisecond, Bounce: 0.06},
		Oklab:  true,
	}

	// SpringStage drives smooth main-stage section and category content
	// transitions with zero bounce.
	SpringStage = ui.Animation{
		Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0},
		Oklab:  true,
	}

	// FadeNonMotion drives opacity crossfades that continue to animate smoothly
	// even when Preferences.ReduceMotion is active on the host desktop.
	FadeNonMotion = ui.Animation{
		Duration:  160 * time.Millisecond,
		Ease:      ui.EaseOut,
		NonMotion: true,
	}
)

// StageTransition wraps dynamic section or category content inside a stable
// flex container whose keyed child glides in with a subtle vertical micro-offset
// and opacity crossfade driven by SpringStage (zero layout flash, zero input
// blocking from exiting ghosts, and automatic ReduceMotion fallback).
//
// Pass a unique key per section or sub-view (e.g. "store/whiteboard",
// "dev/overview", "daily/feed") so switching views triggers a smooth GPU
// enter/exit transition.
func StageTransition(c *ui.Context, key string, body func()) ui.Element {
	if key == "" {
		key = "default"
	}
	return ui.Column().
		Key("stage-" + key).
		Style(style.Of(
			style.Grow(1),
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.MinWidth(0),
			style.MinHeight(0),
			style.Overflow(style.Clip),
			style.Enter(style.Of(style.Y(8), style.Opacity(0))),
			style.Exit(style.Of(style.Y(-6), style.Opacity(0))),
			ui.Animate(&ui.Transition{
				Animation: SpringStage,
				Opacity:   true,
				Pose:      true,
			}),
		)).
		Children(func() {
			if body != nil {
				body()
			}
		})
}

// shellSlotMeta lets SubSidebar and InspectorPanel coordinate seamlessly with
// Shell's outer animated slots and edge resize handles (preventing double-width
// animation, double gaps, or spring lag while actively dragging).
type shellSlotMeta struct {
	inShellSidebar      bool
	sidebarLeadGap      float32
	sidebarTrailGap     float32
	sidebarWidth        float32
	sidebarSnapWidth    bool
	sidebarWidthFn      func() float32
	sidebarCollapsedFn  func() bool
	sidebarSnapWidthFn  func() bool
	inShellInspector    bool
	inspectorWidth      float32
	inspectorResizing   bool
	inspectorWidthFn    func() float32
	inspectorOpenFn     func() bool
	inspectorResizingFn func() bool
}

var (
	shellMetaMu sync.RWMutex
	shellMeta   = map[*ui.Context]shellSlotMeta{}
)

func withShellSidebarSlot(c *ui.Context, leadGap, trailGap, width float32, snapWidth bool, fn func()) {
	if c == nil {
		if fn != nil {
			fn()
		}
		return
	}
	shellMetaMu.Lock()
	prev := shellMeta[c]
	next := prev
	next.inShellSidebar = true
	next.sidebarLeadGap = leadGap
	next.sidebarTrailGap = trailGap
	next.sidebarWidth = width
	next.sidebarSnapWidth = snapWidth
	shellMeta[c] = next
	shellMetaMu.Unlock()

	defer func() {
		shellMetaMu.Lock()
		if !prev.inShellSidebar && !prev.inShellInspector {
			delete(shellMeta, c)
		} else {
			shellMeta[c] = prev
		}
		shellMetaMu.Unlock()
	}()

	if fn != nil {
		fn()
	}
}

func withShellSidebarSlotReactive(c *ui.Context, leadGap, trailGap float32, widthFn func() float32, collapsedFn, snapWidthFn func() bool, fn func()) {
	if c == nil {
		if fn != nil {
			fn()
		}
		return
	}
	shellMetaMu.Lock()
	prev := shellMeta[c]
	next := prev
	next.inShellSidebar = true
	next.sidebarLeadGap = leadGap
	next.sidebarTrailGap = trailGap
	next.sidebarWidthFn = widthFn
	next.sidebarCollapsedFn = collapsedFn
	next.sidebarSnapWidthFn = snapWidthFn
	shellMeta[c] = next
	shellMetaMu.Unlock()

	defer func() {
		shellMetaMu.Lock()
		if !prev.inShellSidebar && !prev.inShellInspector {
			delete(shellMeta, c)
		} else {
			shellMeta[c] = prev
		}
		shellMetaMu.Unlock()
	}()

	if fn != nil {
		fn()
	}
}

func withShellInspectorSlot(c *ui.Context, width float32, resizing bool, fn func()) {
	if c == nil {
		if fn != nil {
			fn()
		}
		return
	}
	shellMetaMu.Lock()
	prev := shellMeta[c]
	next := prev
	next.inShellInspector = true
	next.inspectorWidth = width
	next.inspectorResizing = resizing
	shellMeta[c] = next
	shellMetaMu.Unlock()

	defer func() {
		shellMetaMu.Lock()
		if !prev.inShellSidebar && !prev.inShellInspector {
			delete(shellMeta, c)
		} else {
			shellMeta[c] = prev
		}
		shellMetaMu.Unlock()
	}()

	if fn != nil {
		fn()
	}
}

func withShellInspectorSlotReactive(c *ui.Context, widthFn func() float32, openFn, resizingFn func() bool, fn func()) {
	if c == nil {
		if fn != nil {
			fn()
		}
		return
	}
	shellMetaMu.Lock()
	prev := shellMeta[c]
	next := prev
	next.inShellInspector = true
	next.inspectorWidthFn = widthFn
	next.inspectorOpenFn = openFn
	next.inspectorResizingFn = resizingFn
	shellMeta[c] = next
	shellMetaMu.Unlock()

	defer func() {
		shellMetaMu.Lock()
		if !prev.inShellSidebar && !prev.inShellInspector {
			delete(shellMeta, c)
		} else {
			shellMeta[c] = prev
		}
		shellMetaMu.Unlock()
	}()

	if fn != nil {
		fn()
	}
}

func currentShellMeta(c *ui.Context) shellSlotMeta {
	if c == nil {
		return shellSlotMeta{}
	}
	shellMetaMu.RLock()
	m := shellMeta[c]
	shellMetaMu.RUnlock()
	return m
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
