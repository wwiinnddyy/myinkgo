package myinkui

import (
	"errors"
	"log"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
)

// Canvas mounts an editable ink surface. Construct it inside a MyGo component;
// its subscription and rendering resources follow that component's lifetime.
// Editor mutations and pointer callbacks must run on the owning UI thread.
func Canvas(editor *ink.Editor, attrs ...style.Attr) ui.Element {
	return CanvasWithOptions(editor, Options{}, attrs...)
}

// CanvasWithOptions is Canvas with an injectable arrival clock, error callback,
// cache targets and work counters. Attributes override the default paper style;
// handlers added to the returned element compose with its pointer/key handlers.
func CanvasWithOptions(editor *ink.Editor, options Options, attrs ...style.Attr) ui.Element {
	r := newRenderer(editor, options)
	normalizer := newPointerInput(options.Clock)
	zoomSensitivity := options.ScrollZoomSensitivity
	if zoomSensitivity <= 0 || !validNumber(zoomSensitivity) {
		zoomSensitivity = 0.002
	}
	if zoomSensitivity < 0.0005 {
		zoomSensitivity = 0.0005
	} else if zoomSensitivity > 0.01 {
		zoomSensitivity = 0.01
	}
	if r.renderMode == RenderCombined || r.renderMode == RenderDirectUntiled {
		// Single-layer modes have one retained paint element; its first frame must
		// include the current document just like the separated path.
		r.update(ink.Update{Dry: true, Wet: true, Viewport: true, Reset: true})
	}
	alive, space, releasing := true, false, false
	onTouchSeen := false
	downTouches := make(map[uint64]ink.Vec)
	activeTouch := uint64(0)
	touchDrawing := false
	endScrollPending := false
	endScrollDX, endScrollDY := 0.0, 0.0
	report := options.OnError
	if report == nil {
		report = func(err error) { log.Printf("myinkui: %v", err) }
	}
	repaint := func(el ui.Element) {
		if options.Stats != nil {
			options.Stats.RepaintRequests++
		}
		el.Repaint()
	}
	wetOverlay := options.WetOverlay
	cancel := func() {
		space, releasing = false, false
		touchDrawing, endScrollPending = false, false
		clear(downTouches)
		normalizer.reset()
		if wetOverlay != nil {
			wetOverlay.Cancel()
		}
		editor.Cancel()
	}
	root := ui.Box().Focusable().Role(ui.RoleRegion).Label("Ink canvas").Style(
		style.Background(style.RGB(255, 255, 255)),
		style.MinWidth(0), style.MinHeight(0),
		style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip),
	).Style(attrs...)
	var dry, wet, combined, overlay ui.Element
	root.Children(func() {
		layer := func() ui.Element {
			return ui.Box().PassThrough(true).Style(
				style.Position(style.Absolute), style.Left(0), style.Top(0),
				style.Width(style.Fill), style.Height(style.Fill),
			)
		}
		switch r.renderMode {
		case RenderCombined:
			combined = layer().Draw(func(p *ui.Painter, box ui.Rect) {
				r.stats.CombinedRedraws++
				r.dryPaint(p, box)
				if wetOverlay == nil {
					r.wetPaint(p, box)
				}
			})
		case RenderDirectUntiled:
			combined = layer().Draw(func(p *ui.Painter, box ui.Rect) {
				if wetOverlay == nil {
					r.directPaint(p, box)
				} else {
					r.directDryPaint(p, box)
				}
			})
		case RenderDirectSeparated:
			dry = layer().Draw(r.directDryPaint)
			if wetOverlay == nil {
				wet = layer().Draw(r.directWetPaint)
			}
		default:
			dry = layer().Draw(r.dryPaint)
			if wetOverlay == nil {
				wet = layer().Draw(r.wetPaint)
			}
		}
		if wetOverlay != nil {
			wetOverlay.Mount(editor, report, options.OnSample)
			wetOverlay.SyncBrush(editor.Brush(), editor.Tool(), editor.FingerDrawing(), editor.Viewport().Scale)
		}
		overlay = layer().Draw(r.overlayPaint)
	})
	off := editor.Observe(func(update ink.Update) {
		if !alive {
			return
		}
		if !editor.Active() {
			normalizer.reset()
		}
		r.update(update)
		if wetOverlay != nil && (update.State || update.Viewport || update.Reset) {
			wetOverlay.SyncBrush(editor.Brush(), editor.Tool(), editor.FingerDrawing(), editor.Viewport().Scale)
		}
		if r.renderMode == RenderCombined || r.renderMode == RenderDirectUntiled {
			if update.Dry || (wetOverlay == nil && update.Wet) || update.Viewport || update.Reset {
				repaint(combined)
			}
		} else {
			if update.Dry || update.Viewport || update.Reset {
				repaint(dry)
			}
			if wetOverlay == nil && (update.Wet || update.Viewport || update.Reset) {
				repaint(wet)
			}
		}
		if update.Overlay || update.Viewport || update.Reset {
			repaint(overlay)
		}
	})
	// MyGo may synthesize a final move from PointerUp before PointerRelease.
	// Observe the public capture phase so its release-state pressure is never
	// appended as another in-contact sample. Real zero-pressure moves still pass.
	root.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerUp {
			releasing = true
		} else if ev.Kind == ui.InputPointerDown {
			releasing = false
		}
	})
	dispatch := func(in ink.PointerInput, native bool, delta float64) {
		if options.Stats != nil && in.Kind != ink.Cancel {
			options.Stats.PointerSamples++
		}
		if err := editor.Pointer(in); err != nil {
			report(err)
		} else if options.OnSample != nil && in.Kind != ink.Cancel {
			options.OnSample(SampleInfo{Input: in, NativeClock: native, DeltaMS: delta})
		}
		if !editor.Active() {
			normalizer.reset()
		}
	}
	root.OnPointer(func(ev ui.PointerEvent) {
		if !alive {
			return
		}
		// On Windows/Linux/Web, OnTouch delivers exact per-finger samples while
		// TouchGesture separately synthesizes tap clicks and scroll pans. Avoid
		// duplicating those synthetic touch pointer events once OnTouch is active.
		if onTouchSeen && ev.Pointer == ui.PointerTouch {
			return
		}
		endScrollPending = false
		if releasing && ev.Kind == ui.PointerMove {
			return
		}
		if ev.Kind == ui.PointerRelease || ev.Kind == ui.PointerCancel {
			releasing = false
		}
		if ev.Kind == ui.PointerCancel {
			space = false
		}
		in, deliver, err := normalizer.normalize(ev, space)
		if err != nil {
			report(err)
			return
		}
		if !deliver {
			return
		}
		dispatch(in, normalizer.lastNative, normalizer.lastDelta)
	}).OnTouch(func(ev ui.Touch) {
		if !alive {
			return
		}
		onTouchSeen = true
		pos := ink.Vec{X: float64(ev.X), Y: float64(ev.Y)}
		if !pos.Valid() {
			report(ink.ErrInvalid)
			return
		}
		canDraw := editor.FingerDrawing() && !space && editor.Tool() != ink.PanTool
		switch ev.Phase {
		case ui.TouchBegan:
			_, already := downTouches[ev.ID]
			downTouches[ev.ID] = pos
			endScrollPending = false
			if len(downTouches) >= 2 && touchDrawing {
				// Second finger landed: yield to two-finger pinch/pan.
				touchDrawing = false
				normalizer.reset()
				editor.Cancel()
				return
			}
			if !already && len(downTouches) == 1 && canDraw {
				activeTouch = ev.ID
				touchDrawing = true
				pev := ui.PointerEvent{Kind: ui.PointerPress, Pointer: ui.PointerTouch, Button: 0, X: ev.X, Y: ev.Y, Pressure: ev.Pressure}
				if in, deliver, err := normalizer.normalize(pev, false); err != nil {
					report(err)
					touchDrawing = false
				} else if deliver {
					in.ContactWidth, in.ContactHeight = float64(ev.Width), float64(ev.Height)
					dispatch(in, normalizer.lastNative, normalizer.lastDelta)
				}
			}
		case ui.TouchMoved:
			if _, ok := downTouches[ev.ID]; !ok {
				return
			}
			downTouches[ev.ID] = pos
			if !touchDrawing || ev.ID != activeTouch {
				return
			}
			if !canDraw {
				touchDrawing = false
				normalizer.reset()
				editor.Cancel()
				return
			}
			pev := ui.PointerEvent{Kind: ui.PointerMove, Pointer: ui.PointerTouch, Button: 0, X: ev.X, Y: ev.Y, Pressure: ev.Pressure}
			if in, deliver, err := normalizer.normalize(pev, false); err != nil {
				report(err)
			} else if deliver {
				in.ContactWidth, in.ContactHeight = float64(ev.Width), float64(ev.Height)
				dispatch(in, normalizer.lastNative, normalizer.lastDelta)
			}
		case ui.TouchEnded, ui.TouchCanceled:
			prev, ok := downTouches[ev.ID]
			delete(downTouches, ev.ID)
			if !touchDrawing || ev.ID != activeTouch {
				return
			}
			touchDrawing = false
			if ev.Phase == ui.TouchCanceled {
				normalizer.reset()
				editor.Cancel()
				return
			}
			if ok && (prev.X != pos.X || prev.Y != pos.Y) {
				endScrollPending = true
				endScrollDX = prev.X - pos.X
				endScrollDY = prev.Y - pos.Y
			}
			pev := ui.PointerEvent{Kind: ui.PointerRelease, Pointer: ui.PointerTouch, Button: 0, X: ev.X, Y: ev.Y, Pressure: 0}
			if in, deliver, err := normalizer.normalize(pev, false); err != nil {
				report(err)
			} else if deliver {
				in.ContactWidth, in.ContactHeight = float64(ev.Width), float64(ev.Height)
				dispatch(in, normalizer.lastNative, normalizer.lastDelta)
			}
		}
	}).OnScroll(func(ev ui.ScrollEvent) bool {
		if !alive {
			return false
		}
		if touchDrawing {
			// Single-finger drag is drawing ink; swallow TouchGesture's scroll.
			return true
		}
		if endScrollPending {
			endScrollPending = false
			if math.Abs(float64(ev.DX)-endScrollDX) < 0.01 && math.Abs(float64(ev.DY)-endScrollDY) < 0.01 {
				return true
			}
		}
		anchor := ink.Vec{X: float64(ev.X), Y: float64(ev.Y)}
		delta := ink.Vec{X: float64(ev.DX), Y: float64(ev.DY)}
		if !anchor.Valid() || !delta.Valid() {
			report(ink.ErrInvalid)
			return true
		}
		var err error
		if ev.Mods&(ui.Ctrl|ui.Cmd) != 0 {
			err = editor.Zoom(anchor, math.Exp(-delta.Y*zoomSensitivity))
		} else {
			err = editor.Pan(ink.Vec{X: -delta.X, Y: -delta.Y})
		}
		// Navigation is deliberately frozen during contact ink/edit gestures.
		if err != nil && !errors.Is(err, ink.ErrActive) {
			report(err)
		}
		return true
	}).OnPinch(func(ev ui.Pinch) {
		if !alive {
			return
		}
		anchor := ink.Vec{X: float64(ev.X), Y: float64(ev.Y)}
		factor := float64(ev.Scale)
		if !anchor.Valid() || !validNumber(factor) || factor <= 0 || !validNumber(float64(ev.Rotation)) {
			report(ink.ErrInvalid)
			return
		}
		if err := editor.Pinch(anchor, factor); err != nil && !errors.Is(err, ink.ErrActive) {
			report(err)
		}
	}).OnKey(func(ev ui.KeyEvent) bool {
		if !alive {
			return false
		}
		var err error
		switch {
		case ev.Key == ui.KeySpace && ev.Mods == 0:
			space = true
		case ev.Key == ui.KeyEscape:
			cancel()
		case (ev.Key == ui.KeyDelete || ev.Key == ui.KeyBackspace) && ev.Mods == 0:
			_, err = editor.DeleteSelection()
		case ev.Key == ui.KeyZ && ev.Mods == ui.Cmd:
			_, err = editor.Undo()
		case ev.Key == ui.KeyZ && ev.Mods == ui.Cmd|ui.Shift || ev.Key == ui.KeyY && ev.Mods == ui.Ctrl:
			_, err = editor.Redo()
		default:
			return false
		}
		if err != nil {
			report(err)
		}
		return true
	}).OnKeyUp(func(ev ui.KeyEvent) bool {
		if alive && ev.Key == ui.KeySpace {
			space = false
			return true
		}
		return false
	}).OnFocus(func(focused bool) {
		if alive && !focused {
			cancel()
		}
	})
	ui.OnCleanup(func() {
		alive = false
		off()
		cancel()
		if wetOverlay != nil {
			wetOverlay.Dispose()
		}
		r.dispose()
	})
	return root
}
