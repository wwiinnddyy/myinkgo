package myinkui

import (
	"math"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
)

func canvasEditor(t *testing.T, finger bool) *ink.Editor {
	t.Helper()
	e, err := ink.NewEditor(ink.Snapshot{}, ink.EditorOptions{FingerDrawing: finger})
	if err != nil {
		t.Fatal(err)
	}
	b := ink.DefaultPen()
	b.Smoothing = ink.SmoothingOff
	if err := e.SetBrush(b); err != nil {
		t.Fatal(err)
	}
	return e
}

func canvasOptions(t *testing.T, stats *Stats) Options {
	t.Helper()
	var clock float64
	return Options{
		Clock: func() float64 { clock += .25; return clock }, Stats: stats,
		OnError: func(err error) { t.Errorf("canvas error: %v", err) },
	}
}

func canvasTester(t *testing.T, e *ink.Editor, options Options) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func() {
		CanvasWithOptions(e, options, style.Width(160), style.Height(120))
	}, 240, 180)
	t.Cleanup(tt.Close)
	return tt
}

func TestCanvasCapturesReleaseOutsideAndComposesHandlers(t *testing.T) {
	e := canvasEditor(t, false)
	var stats Stats
	pointerCalls, keyCalls := 0, 0
	options := canvasOptions(t, &stats)
	tt := ui.NewTester(func() {
		CanvasWithOptions(e, options, style.Width(100), style.Height(80)).
			OnPointer(func(ui.PointerEvent) { pointerCalls++ }).
			OnKey(func(ui.KeyEvent) bool { keyCalls++; return false })
	}, 240, 180)
	defer tt.Close()
	if r, ok := tt.Find("Ink canvas"); !ok || r.W != 100 || r.H != 80 {
		t.Fatalf("canvas attributes/accessibility label: %+v, found %v", r, ok)
	}
	// Hover is not contact, even with a pen device and a nonzero pressure.
	tt.UsePointer(ui.PointerPen, .4)
	tt.MoveTo(ui.Point{X: 20, Y: 20})
	if e.Active() || e.Document().Len() != 0 {
		t.Fatal("hover started ink")
	}
	tt.PressButton(ui.Point{X: 20, Y: 20}, 0, 1)
	tt.MoveTo(ui.Point{X: 150, Y: 100})
	tt.ReleaseButton(ui.Point{X: 180, Y: 130}, 0)
	if e.Active() || e.Document().Len() != 1 || pointerCalls < 3 {
		t.Fatalf("outside release lost capture or replaced handlers: active %v, strokes %d, callbacks %d", e.Active(), e.Document().Len(), pointerCalls)
	}
	s := e.Snapshot().StrokeAt(0)
	if p := s.PointAt(s.PointCount() - 1).Position; p != (ink.Vec{X: 180, Y: 130}) {
		t.Fatalf("outside release position %+v", p)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if e.Document().Len() != 0 || keyCalls == 0 {
		t.Fatal("caller key handler replaced undo")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if e.Document().Len() != 1 {
		t.Fatal("redo shortcut did not restore stroke")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Key(ui.Ctrl, ui.KeyY)
	if e.Document().Len() != 1 {
		t.Fatal("Ctrl+Y did not redo")
	}
	if err := e.SetSelection([]ink.StrokeID{s.ID()}, false); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyBackspace)
	if e.Document().Len() != 0 {
		t.Fatal("Backspace did not delete selection")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if err := e.SetSelection([]ink.StrokeID{s.ID()}, false); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyDelete)
	if e.Document().Len() != 0 {
		t.Fatal("Delete did not delete selection")
	}
}

func TestCanvasPenStationaryPressureAndReleaseState(t *testing.T) {
	e := canvasEditor(t, false)
	tt := canvasTester(t, e, canvasOptions(t, nil))
	p := ui.Point{X: 40, Y: 40}
	tt.UsePointer(ui.PointerPen, .15)
	tt.PressButton(p, 0, 1)
	tt.UsePointer(ui.PointerPen, .9)
	tt.MoveTo(p)
	if b := e.ActiveBuilder(); b == nil {
		t.Fatal("stationary pressure lost active stroke")
	} else if last, ok := b.LastSample(); !ok || last.Pressure != float64(float32(.9)) || !last.PressureKnown {
		t.Fatalf("stationary pressure not delivered: %+v", last)
	}
	tt.UsePointer(ui.PointerPen, 0)
	tt.ReleaseButton(ui.Point{X: 60, Y: 40}, 0)
	s := e.Snapshot().StrokeAt(0)
	first, last := s.PointAt(0), s.PointAt(s.PointCount()-1)
	if last.Pressure != float64(float32(.9)) || !last.PressureKnown || last.Radius <= first.Radius || last.Position != (ink.Vec{X: 60, Y: 40}) || last.Time != .5 {
		t.Fatalf("release zero shrank/lost contact: first %+v, last %+v", first, last)
	}
	// The mouse's fallback 0.5 is retained without claiming a pressure sensor.
	tt.UsePointer(ui.PointerMouse, .5)
	tt.ClickAt(ui.Point{X: 80, Y: 60})
	mouse := e.Snapshot().StrokeAt(1)
	if mouse.PointAt(0).PressureKnown {
		t.Fatal("mouse fallback pressure marked as measured")
	}
}

func TestCanvasCancellationAndToolReplacement(t *testing.T) {
	for _, reason := range []string{"capture", "escape", "focus", "tool"} {
		t.Run(reason, func(t *testing.T) {
			e := canvasEditor(t, false)
			tt := canvasTester(t, e, canvasOptions(t, nil))
			tt.PressButton(ui.Point{X: 30, Y: 30}, 0, 1)
			tt.MoveTo(ui.Point{X: 80, Y: 50})
			switch reason {
			case "capture":
				tt.CancelPress()
			case "escape":
				tt.Key(0, ui.KeyEscape)
			case "focus":
				tt.SetFocused(false)
				tt.SetFocused(true)
			case "tool":
				if err := e.SetTool(ink.HighlighterTool); err != nil {
					t.Fatal(err)
				}
			}
			tt.ReleaseButton(ui.Point{X: 100, Y: 60}, 0)
			if e.Active() || e.Document().Len() != 0 || e.Document().CanUndo() {
				t.Fatal("canceled stroke entered document/history")
			}
			tt.ClickAt(ui.Point{X: 40, Y: 40})
			if e.Document().Len() != 1 {
				t.Fatal("next gesture unusable after cancellation")
			}
		})
	}
}

func TestCanvasSpaceAndMiddlePanClearOnLoss(t *testing.T) {
	e := canvasEditor(t, false)
	tt := canvasTester(t, e, canvasOptions(t, nil))
	if err := tt.Focus("Ink canvas"); err != nil {
		t.Fatal(err)
	}
	tt.KeyPress(0, ui.KeySpace)
	tt.PressButton(ui.Point{X: 30, Y: 30}, 0, 1)
	tt.MoveTo(ui.Point{X: 50, Y: 45})
	tt.ReleaseButton(ui.Point{X: 50, Y: 45}, 0)
	if e.Viewport().Translation != (ink.Vec{X: 20, Y: 15}) || e.Document().Len() != 0 {
		t.Fatal("Space+primary did not pan")
	}
	tt.KeyRelease(0, ui.KeySpace)
	tt.PressButton(ui.Point{X: 30, Y: 30}, 2, 1)
	tt.MoveTo(ui.Point{X: 40, Y: 40})
	tt.ReleaseButton(ui.Point{X: 40, Y: 40}, 2)
	if e.Viewport().Translation != (ink.Vec{X: 30, Y: 25}) || e.Document().Len() != 0 {
		t.Fatal("middle button did not pan")
	}
	// Capture loss must release the Space override even when the application
	// never receives its key-up; the following primary contact should ink.
	tt.KeyPress(0, ui.KeySpace)
	tt.PressButton(ui.Point{X: 30, Y: 30}, 0, 1)
	tt.CancelPress()
	tt.ClickAt(ui.Point{X: 40, Y: 40})
	if e.Document().Len() != 1 {
		t.Fatal("capture loss left Space panning latched")
	}
	tt.KeyPress(0, ui.KeySpace)
	tt.SetFocused(false)
	tt.SetFocused(true)
	tt.ClickAt(ui.Point{X: 60, Y: 40})
	if e.Document().Len() != 2 {
		t.Fatal("focus loss left Space panning latched")
	}
}

func TestCanvasWheelAnchorAndFrozenPenNavigation(t *testing.T) {
	e := canvasEditor(t, false)
	tt := canvasTester(t, e, canvasOptions(t, nil))
	p := ui.Point{X: 70, Y: 50}
	tt.Scroll(p, 8, 12)
	if e.Viewport().Translation != (ink.Vec{X: -8, Y: -12}) {
		t.Fatal("wheel did not pan by its DIP distance")
	}
	anchor := ink.Vec{X: float64(p.X), Y: float64(p.Y)}
	before := e.Viewport().ScreenToWorld(anchor)
	tt.Wheel(p, 0, -60, true, ui.Cmd)
	if e.Viewport().Scale <= 1 || e.Viewport().ScreenToWorld(anchor).Sub(before).Length() > 1e-9 {
		t.Fatal("wheel zoom did not preserve cursor anchor")
	}
	tt.UsePointer(ui.PointerPen, .7)
	tt.PressButton(p, 0, 1)
	frozen := e.Viewport()
	tt.Scroll(p, 20, 30)
	tt.Wheel(p, 0, -50, true, ui.Ctrl)
	tt.Pinch(p, 1.5)
	if e.Viewport() != frozen || !e.Active() {
		t.Fatal("navigation interrupted a pen contact")
	}
	tt.ReleaseButton(p, 0)
	if e.Document().Len() != 1 {
		t.Fatal("frozen navigation lost pen stroke")
	}
}

func TestCanvasFingerPanAndPinchCancelsFingerInk(t *testing.T) {
	for _, draw := range []bool{false, true} {
		t.Run(map[bool]string{false: "navigation", true: "drawing"}[draw], func(t *testing.T) {
			e := canvasEditor(t, draw)
			tt := canvasTester(t, e, canvasOptions(t, nil))
			// FingerDown/FingerMove in this pinned MyGo omit PointerTouch.
			// Use the public typed pointer path, as native backends report it.
			tt.UsePointer(ui.PointerTouch, .5)
			tt.PressButton(ui.Point{X: 40, Y: 40}, 0, 1)
			tt.MoveTo(ui.Point{X: 60, Y: 50})
			if !draw && e.Viewport().Translation != (ink.Vec{X: 20, Y: 10}) {
				t.Fatalf("finger pan missing or double-applied: %+v", e.Viewport())
			}
			if draw && e.ActiveBuilder() == nil {
				t.Fatal("explicit finger drawing did not start ink")
			}
			p := ui.Point{X: 60, Y: 50}
			anchor := ink.Vec{X: 60, Y: 50}
			before := e.Viewport().ScreenToWorld(anchor)
			tt.Pinch(p, 1.5)
			if e.Active() || e.Viewport().Scale != 1.5 || e.Viewport().ScreenToWorld(anchor).Sub(before).Length() > 1e-9 {
				t.Fatal("pinch did not cancel finger contact/zoom at centroid")
			}
			tt.ReleaseButton(p, 0)
			if e.Document().Len() != 0 || e.Document().CanUndo() {
				t.Fatal("pinch committed the provisional finger stroke")
			}
			// A fresh gesture still honors the configured finger mode.
			tt.PressButton(ui.Point{X: 80, Y: 60}, 0, 1)
			tt.ReleaseButton(ui.Point{X: 80, Y: 60}, 0)
			want := 0
			if draw {
				want = 1
			}
			if e.Document().Len() != want {
				t.Fatalf("finger mode after pinch: %d strokes, want %d", e.Document().Len(), want)
			}
		})
	}
}

func TestCanvasInvalidPinchReportsWithoutCancelingContact(t *testing.T) {
	e := canvasEditor(t, true)
	options := canvasOptions(t, nil)
	errors := 0
	options.OnError = func(error) { errors++ }
	tt := canvasTester(t, e, options)
	tt.FingerDown(ui.Point{X: 40, Y: 40})
	before := e.Viewport()
	for _, factor := range []float32{-1, float32(math.NaN()), float32(math.Inf(1))} {
		tt.Pinch(ui.Point{X: 40, Y: 40}, factor)
	}
	if errors != 3 || !e.Active() || e.Viewport() != before {
		t.Fatalf("invalid pinch mutated contact: errors %d, active %v, viewport %+v", errors, e.Active(), e.Viewport())
	}
	tt.FingerCancel()
}

func TestCanvasProgrammaticRepaintAndOwnerDisposal(t *testing.T) {
	e := canvasEditor(t, false)
	var stats Stats
	options := canvasOptions(t, &stats)
	show := ui.NewSignal(true)
	mounts := 0
	tt := ui.NewTester(func() {
		ui.Show(show, func() {
			mounts++
			CanvasWithOptions(e, options)
		})
	}, 160, 120)
	defer tt.Close()
	base := stats.RepaintRequests
	if err := e.Pan(ink.Vec{X: 5, Y: 7}); err != nil {
		t.Fatal(err)
	}
	if stats.RepaintRequests != base+3 {
		t.Fatalf("viewport requested %d repaints, want 3", stats.RepaintRequests-base)
	}
	tt.Frame()
	b := e.Brush()
	b.Width = 8
	base = stats.RepaintRequests
	if err := e.SetBrush(b); err != nil {
		t.Fatal(err)
	}
	if stats.RepaintRequests != base {
		t.Fatal("state-only brush update repainted ink")
	}
	tt.PressButton(ui.Point{X: 30, Y: 30}, 0, 1)
	tt.MoveTo(ui.Point{X: 50, Y: 40})
	if mounts != 1 {
		t.Fatal("input reconstructed the retained canvas")
	}
	show.Set(false)
	tt.Frame()
	if e.Active() || e.Document().Len() != 0 || e.Document().CanUndo() {
		t.Fatal("view disposal committed or retained active ink")
	}
	base, samples := stats.RepaintRequests, stats.PointerSamples
	if err := e.Pan(ink.Vec{X: 1, Y: 1}); err != nil {
		t.Fatal(err)
	}
	tt.ReleaseButton(ui.Point{X: 60, Y: 50}, 0)
	tt.ClickAt(ui.Point{X: 60, Y: 50})
	tt.Frame()
	if stats.RepaintRequests != base || stats.PointerSamples != samples || e.Document().Len() != 0 {
		t.Fatal("disposed view retained a subscription or input callback")
	}
}
