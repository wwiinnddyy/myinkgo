package myinkui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
)

func TestRendererCustomTileAndSpanOptions(t *testing.T) {
	e, err := ink.NewEditor(ink.Snapshot{}, ink.EditorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	r := newRenderer(e, Options{
		TileDIP:               512,
		TileGutter:            4,
		SpanSegments:          32,
		MaxDensity:            2,
		TessellationTolerance: 0.5,
	})
	if r.tileDIP != 512 || r.tileGutter != 4 || r.spanSegments != 32 || r.maxDensity != 2 || r.tessTolerance != 0.5 {
		t.Fatalf("unexpected renderer options: tile=%v gutter=%d span=%d maxD=%v tol=%v",
			r.tileDIP, r.tileGutter, r.spanSegments, r.maxDensity, r.tessTolerance)
	}
	if got := r.tilePixels(1); got != 520 {
		t.Fatalf("tilePixels(1)=%d, want 520", got)
	}
	if got := r.densityBucket(8); got != 2 {
		t.Fatalf("densityBucket(8)=%v, want 2", got)
	}
}

func TestCanvasOnSampleReportsNativeClockAndReleaseDelta(t *testing.T) {
	e, err := ink.NewEditor(ink.Snapshot{}, ink.EditorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var samples []SampleInfo
	tester := ui.NewTester(func() {
		CanvasWithOptions(e, Options{
			OnSample: func(info SampleInfo) { samples = append(samples, info) },
		})
	}, 400, 300)
	defer tester.Close()

	// Fallback clock sequence via Tester mouse drag.
	tester.Drag(ui.Point{X: 20, Y: 20}, ui.Point{X: 120, Y: 40})
	if len(samples) < 2 {
		t.Fatalf("expected >=2 samples, got %d", len(samples))
	}
	last := samples[len(samples)-1]
	if last.Input.Kind != ink.Release {
		t.Fatalf("expected last sample Release, got %v", last.Input.Kind)
	}
	if last.DeltaMS < 0 {
		t.Fatalf("unexpected negative DeltaMS: %v", last.DeltaMS)
	}

	// Native clock preservation on pointerInput directly.
	n := newPointerInput(nil)
	_, ok, err := n.normalize(ui.PointerEvent{Kind: ui.PointerPress, Pointer: ui.PointerPen, Button: 0, X: 10, Y: 10, Time: 100, Pressure: 0.4, TiltX: 12, TiltY: -8, Twist: 33}, false)
	if err != nil || !ok || !n.lastNative || n.lastDelta != 0 {
		t.Fatalf("press normalize mismatch: ok=%v err=%v native=%v delta=%v", ok, err, n.lastNative, n.lastDelta)
	}
	_, ok, err = n.normalize(ui.PointerEvent{Kind: ui.PointerRelease, Pointer: ui.PointerPen, Button: 0, X: 20, Y: 10, Time: 116, Pressure: 0, TiltX: 12, TiltY: -8, Twist: 33}, false)
	if err != nil || !ok || !n.lastNative || n.lastDelta != 16 {
		t.Fatalf("release normalize mismatch: ok=%v err=%v native=%v delta=%v", ok, err, n.lastNative, n.lastDelta)
	}
}

func TestCanvasOnTouchDrawsAndSuppressesWindowsGesturePan(t *testing.T) {
	e, err := ink.NewEditor(ink.Snapshot{}, ink.EditorOptions{FingerDrawing: true})
	if err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(func() {
		Canvas(e)
	}, 400, 300)
	defer tester.Close()

	// 1. Single-finger drag writes one stroke and swallows TouchGesture scroll pans.
	vp0 := e.Viewport()
	tester.Touch(1, ui.TouchBegan, ui.Point{X: 40, Y: 40})
	tester.Touch(1, ui.TouchMoved, ui.Point{X: 80, Y: 45})
	tester.Scroll(ui.Point{X: 40, Y: 40}, -40, -5)
	tester.Touch(1, ui.TouchEnded, ui.Point{X: 120, Y: 50})
	tester.Scroll(ui.Point{X: 80, Y: 45}, -40, -5)
	if e.Document().Len() != 1 {
		t.Fatalf("touch drag wrote %d strokes, want 1", e.Document().Len())
	}
	if e.Viewport() != vp0 {
		t.Fatalf("touch drag should not pan viewport: got %+v want %+v", e.Viewport(), vp0)
	}

	// Real mouse wheel scroll right after touch release still pans.
	tester.Scroll(ui.Point{X: 100, Y: 100}, 0, 20)
	if e.Viewport() == vp0 {
		t.Fatal("subsequent wheel scroll was swallowed")
	}

	// 2. Synthetic PointerTouch tap emitted by TouchGesture after OnTouch must not double-write.
	tester.Touch(2, ui.TouchBegan, ui.Point{X: 60, Y: 60})
	tester.Touch(2, ui.TouchEnded, ui.Point{X: 60, Y: 60})
	tester.UsePointer(ui.PointerTouch, 0.5)
	tester.Press(ui.Point{X: 60, Y: 60}, 0)
	tester.Release(ui.Point{X: 60, Y: 60})
	tester.UsePointer(ui.PointerMouse, 0)
	if e.Document().Len() != 2 {
		t.Fatalf("touch tap wrote %d strokes total, want 2 (no duplicate)", e.Document().Len())
	}

	// 3. Second finger landing cancels the active touch stroke.
	tester.Touch(3, ui.TouchBegan, ui.Point{X: 40, Y: 80})
	tester.Touch(3, ui.TouchMoved, ui.Point{X: 70, Y: 80})
	tester.Touch(4, ui.TouchBegan, ui.Point{X: 120, Y: 80})
	tester.Touch(3, ui.TouchEnded, ui.Point{X: 70, Y: 80})
	tester.Touch(4, ui.TouchEnded, ui.Point{X: 120, Y: 80})
	if e.Document().Len() != 2 {
		t.Fatalf("two-finger gesture committed a stroke: len=%d, want 2", e.Document().Len())
	}

	// 4. With FingerDrawing disabled, touch drag pans normally without writing ink.
	e.SetFingerDrawing(false)
	vp1 := e.Viewport()
	tester.Touch(5, ui.TouchBegan, ui.Point{X: 40, Y: 120})
	tester.Touch(5, ui.TouchMoved, ui.Point{X: 80, Y: 120})
	tester.Scroll(ui.Point{X: 40, Y: 120}, -40, 0)
	tester.Touch(5, ui.TouchEnded, ui.Point{X: 80, Y: 120})
	if e.Document().Len() != 2 {
		t.Fatalf("disabled finger drawing wrote stroke: len=%d, want 2", e.Document().Len())
	}
	if e.Viewport() == vp1 {
		t.Fatal("disabled finger drawing should pan on touch drag")
	}
}

func TestRenderDirectUntiledBaselineAndStats(t *testing.T) {
	e, err := ink.NewEditor(ink.Snapshot{}, ink.EditorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var stats Stats
	tester := ui.NewTester(func() {
		CanvasWithOptions(e, Options{RenderMode: RenderDirectUntiled, Stats: &stats})
	}, 400, 300)
	defer tester.Close()

	tester.Drag(ui.Point{X: 20, Y: 40}, ui.Point{X: 160, Y: 80})
	tester.Frame()
	if stats.DirectRedraws == 0 || stats.DirectStrokesPainted == 0 {
		t.Fatalf("expected direct mode counters >0, got %+v", stats)
	}
	if stats.CanvasCreations != 0 {
		t.Fatalf("direct untiled mode should create 0 canvases, got %d", stats.CanvasCreations)
	}
	if e.Document().Len() != 1 {
		t.Fatalf("strokes=%d, want 1", e.Document().Len())
	}
}

func TestRenderDirectSeparatedSkipsDryRedrawAndZeroCanvases(t *testing.T) {
	e, err := ink.NewEditor(ink.Snapshot{}, ink.EditorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var stats Stats
	tester := ui.NewTester(func() {
		CanvasWithOptions(e, Options{RenderMode: RenderDirectSeparated, Stats: &stats})
	}, 400, 300)
	defer tester.Close()

	// Seed one dry stroke.
	tester.Drag(ui.Point{X: 20, Y: 40}, ui.Point{X: 160, Y: 80})
	tester.Frame()
	dryAfterSeed := stats.DirectRedraws
	if dryAfterSeed == 0 || stats.CanvasCreations != 0 {
		t.Fatalf("unexpected seed stats: %+v", stats)
	}
	// Start a second wet stroke (initial Press also focuses root).
	tester.Press(ui.Point{X: 40, Y: 120}, 0)
	tester.Frame()
	dryAfterPress := stats.DirectRedraws
	tester.MoveTo(ui.Point{X: 80, Y: 125})
	tester.MoveTo(ui.Point{X: 120, Y: 130})
	tester.Frame()
	if stats.DirectRedraws != dryAfterPress {
		t.Fatalf("wet moves must not redraw dry layer in RenderDirectSeparated: before=%d after=%d", dryAfterPress, stats.DirectRedraws)
	}
	tester.Release(ui.Point{X: 140, Y: 135})
	tester.Frame()
	if stats.DirectRedraws <= dryAfterPress {
		t.Fatalf("expected dry layer redraw on pen-up commit: before=%d after=%d", dryAfterPress, stats.DirectRedraws)
	}
	if stats.CanvasCreations != 0 {
		t.Fatalf("direct separated mode should create 0 canvases, got %d", stats.CanvasCreations)
	}
}

type fakeWetOverlay struct {
	mounted  bool
	syncs    int
	cancels  int
	disposed bool
}

func (f *fakeWetOverlay) Mount(_ *ink.Editor, _ func(error), _ func(SampleInfo)) {
	f.mounted = true
}
func (f *fakeWetOverlay) SyncBrush(_ ink.Brush, _ ink.Tool, _ bool, _ float64) {
	f.syncs++
}
func (f *fakeWetOverlay) Cancel() {
	f.cancels++
}
func (f *fakeWetOverlay) Dispose() {
	f.disposed = true
}

func TestCanvasWetOverlayLifecycle(t *testing.T) {
	e, err := ink.NewEditor(ink.Snapshot{}, ink.EditorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ov := &fakeWetOverlay{}
	tester := ui.NewTester(func() {
		CanvasWithOptions(e, Options{WetOverlay: ov})
	}, 400, 300)

	if !ov.mounted || ov.syncs == 0 {
		t.Fatalf("overlay not mounted/synced: %+v", ov)
	}
	_ = e.SetTool(ink.HighlighterTool)
	tester.Frame()
	if ov.syncs < 2 {
		t.Fatalf("expected SyncBrush on tool change, got %d", ov.syncs)
	}
	if err := tester.Focus("Ink canvas"); err != nil {
		t.Fatal(err)
	}
	tester.KeyPress(0, ui.KeyEscape)
	tester.KeyRelease(0, ui.KeyEscape)
	if ov.cancels == 0 {
		t.Fatal("expected Escape to cancel WetOverlay")
	}
	tester.Close()
	if !ov.disposed {
		t.Fatal("expected Dispose on cleanup")
	}
}
