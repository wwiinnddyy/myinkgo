package myinkgo

import (
	"bytes"
	"math"
	"testing"
)

func newTestEditor(t *testing.T) *Editor {
	t.Helper()
	e, err := NewEditor(Snapshot{}, EditorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	b := DefaultPen()
	b.Smoothing = SmoothingOff
	if err = e.SetBrush(b); err != nil {
		t.Fatal(err)
	}
	return e
}
func pointer(t *testing.T, e *Editor, k InputKind, x, y, ms float64) {
	t.Helper()
	if err := e.Pointer(PointerInput{Kind: k, Sample: Sample{Position: Vec{x, y}, Time: ms, Pressure: .8, PressureKnown: true}, Device: Stylus}); err != nil {
		t.Fatal(err)
	}
}
func drawTestLine(t *testing.T, e *Editor, a, b Vec) {
	t.Helper()
	pointer(t, e, Press, a.X, a.Y, 10)
	pointer(t, e, Move, b.X, b.Y, 20)
	pointer(t, e, Release, b.X, b.Y, 21)
}
func editorBytes(t *testing.T, e *Editor) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := Encode(&b, e.Snapshot()); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func TestEditorDrawCancelReleaseAndBrushSnapshot(t *testing.T) {
	e := newTestEditor(t)
	updates := 0
	off := e.Observe(func(u Update) { updates++ })
	pointer(t, e, Press, 0, 0, 10)
	b := e.Brush()
	b.Width = 50
	e.SetBrush(b)
	pointer(t, e, Move, 20, 0, 20)
	if e.Document().Len() != 0 || e.Document().Dirty() {
		t.Fatal("wet input mutated content")
	}
	err := e.Pointer(PointerInput{Kind: Release, Sample: Sample{Position: Vec{25, 0}, Time: 21, Pressure: 0, PressureKnown: true}, Device: Stylus})
	if err != nil {
		t.Fatal(err)
	}
	s := e.Snapshot().StrokeAt(0)
	if s.Brush().Width != 5 || s.PointAt(s.PointCount()-1).Pressure != .8 || s.PointAt(s.PointCount()-1).Position != (Vec{25, 0}) {
		t.Fatal("brush/release altered contact", s.Brush(), s.PointAt(s.PointCount()-1))
	}
	if e.ActiveBuilder() != nil || !e.Document().CanUndo() {
		t.Fatal("handoff incomplete")
	}
	before := editorBytes(t, e)
	pointer(t, e, Press, 100, 100, 30)
	pointer(t, e, Move, 120, 120, 40)
	e.Cancel()
	if !bytes.Equal(before, editorBytes(t, e)) {
		t.Fatal("cancel mutated document")
	}
	pointer(t, e, Press, 100, 100, 50)
	e.SetTool(HighlighterTool)
	if e.Active() {
		t.Fatal("tool switch failed to cancel")
	}
	n := updates
	off()
	e.SetTool(PenTool)
	if updates != n {
		t.Fatal("observer leaked")
	}
}
func TestEditorEraserPreviewHistoryAndSavepoint(t *testing.T) {
	e := newTestEditor(t)
	drawTestLine(t, e, Vec{0, 0}, Vec{100, 0})
	e.MarkSaved()
	original := editorBytes(t, e)
	notifications := 0
	e.Document().Observe(func(Change) { notifications++ })
	e.SetTool(PartialEraserTool)
	e.SetEraserRadius(5)
	pointer(t, e, Press, 50, -20, 30)
	pointer(t, e, Move, 50, 20, 40)
	if !bytes.Equal(original, editorBytes(t, e)) || notifications != 0 || e.Document().Dirty() {
		t.Fatal("preview leaked to persistence/history")
	}
	if len(e.ViewQuery(Rectangle(Vec{-10, -10}, Vec{110, 10}))) != 2 {
		t.Fatal("preview did not split")
	}
	e.Cancel()
	if !bytes.Equal(original, editorBytes(t, e)) || e.Document().CanRedo() {
		t.Fatal("cancel changed history")
	}
	pointer(t, e, Press, 50, -20, 50)
	pointer(t, e, Release, 50, 20, 60)
	if e.Document().Len() != 2 || notifications != 1 || !e.Document().Dirty() {
		t.Fatal("erase did not commit once")
	}
	e.Undo()
	if !bytes.Equal(original, editorBytes(t, e)) || e.Document().Dirty() {
		t.Fatal("undo did not restore saved bytes")
	}
	e.Redo()
	if e.Document().Len() != 2 {
		t.Fatal("redo failed")
	}
	e.SetTool(WholeEraserTool)
	pointer(t, e, Press, -10, 0, 70)
	pointer(t, e, Release, 110, 0, 80)
	if e.Document().Len() != 0 {
		t.Fatal("fast whole sweep missed fragments")
	}
}
func TestEditorSelectionTransformsAndCancellation(t *testing.T) {
	e := newTestEditor(t)
	drawTestLine(t, e, Vec{30, 50}, Vec{90, 50})
	e.SetTool(RectangleTool)
	pointer(t, e, Press, 20, 30, 30)
	pointer(t, e, Release, 100, 70, 40)
	if len(e.SelectionIDs()) != 1 {
		t.Fatal("marquee failed")
	}
	original := editorBytes(t, e)
	pointer(t, e, Press, 60, 50, 50)
	pointer(t, e, Move, 70, 60, 60)
	pointer(t, e, Move, 80, 70, 70)
	if !bytes.Equal(original, editorBytes(t, e)) {
		t.Fatal("transform preview committed")
	}
	s := e.ViewQuery(Rectangle(Vec{0, 0}, Vec{200, 200}))[0]
	if s.PointAt(0).Position != (Vec{50, 70}) {
		t.Fatal("preview accumulated drift", s.PointAt(0).Position)
	}
	e.Cancel()
	if !bytes.Equal(original, editorBytes(t, e)) {
		t.Fatal("cancel lost originals")
	}
	if _, err := e.TransformSelection(Transform{Pivot: Vec{60, 50}, Scale: 2, Rotation: math.Pi / 2}); err != nil {
		t.Fatal(err)
	}
	s = e.Snapshot().StrokeAt(0)
	if math.Abs(s.PointAt(0).Position.X-60) > 1e-8 || math.Abs(s.PointAt(0).Position.Y+10) > 1e-8 || s.Brush().Width != 10 {
		t.Fatal("rotate/scale failed", s.PointAt(0), s.Brush())
	}
	e.Undo()
	if !bytes.Equal(original, editorBytes(t, e)) {
		t.Fatal("transform undo failed")
	}
	// A no-op transform and cancelled preview must preserve an existing redo branch.
	e.TransformSelection(Transform{Scale: 1})
	if !e.Document().CanRedo() {
		t.Fatal("noop cleared redo")
	}
	e.DeleteSelection()
	if len(e.SelectionIDs()) != 0 {
		t.Fatal("removed selection not pruned")
	}
}
func TestEditorNavigationFingerAndFailedOpen(t *testing.T) {
	e := newTestEditor(t)
	drawTestLine(t, e, Vec{0, 0}, Vec{100, 0})
	original := editorBytes(t, e)
	v := Viewport{Translation: Vec{40, -20}, Scale: 2}
	if err := e.SetViewport(v); err != nil {
		t.Fatal(err)
	}
	e.Zoom(Vec{80, 50}, 1.5)
	e.Pan(Vec{10, 20})
	if !bytes.Equal(original, editorBytes(t, e)) {
		t.Fatal("navigation changed content")
	}
	if err := e.Decode(bytes.NewReader([]byte("bad")), DecodeOptions{}); err == nil {
		t.Fatal("accepted bad open")
	}
	if !bytes.Equal(original, editorBytes(t, e)) {
		t.Fatal("bad open changed editor")
	}
	e.ResetViewport()
	finger := func(k InputKind, p Vec, ms float64) {
		if err := e.Pointer(PointerInput{Kind: k, Sample: Sample{Position: p, Time: ms}, Device: Finger}); err != nil {
			t.Fatal(err)
		}
	}
	finger(Press, Vec{20, 20}, 1)
	finger(Move, Vec{40, 50}, 2)
	finger(Release, Vec{40, 50}, 3)
	if e.Viewport().Translation != (Vec{20, 30}) || e.Document().Len() != 1 {
		t.Fatal("default finger failed pan")
	}
	e.SetFingerDrawing(true)
	finger(Press, Vec{0, 0}, 4)
	finger(Move, Vec{10, 10}, 5)
	if err := e.Pinch(Vec{30, 30}, 2); err != nil {
		t.Fatal(err)
	}
	finger(Release, Vec{10, 10}, 6)
	if e.Active() || e.Document().Len() != 1 {
		t.Fatal("pinch left unwanted finger ink")
	}
	pointer(t, e, Press, 0, 0, 10)
	if err := e.Zoom(Vec{}, 2); err != ErrActive {
		t.Fatal("navigation during pen", err)
	}
	e.Cancel()
	if err := e.Load(e.Snapshot()); err != nil {
		t.Fatal(err)
	}
	if e.Document().CanUndo() || e.Document().Dirty() || e.Viewport() != DefaultViewport() {
		t.Fatal("load did not reset transient state")
	}
}
func TestEditorChiselNibAndMarkerProduceDistinctWidths(t *testing.T) {
	pen := DefaultPen()
	pen.Tip, pen.NibAspect, pen.NibAngle = ChiselTip, .1, 0
	horizontal := pen.RadiusAt(1, Vec{X: 10})
	vertical := pen.RadiusAt(1, Vec{Y: 10})
	if vertical <= horizontal*4 {
		t.Fatalf("chisel radii did not vary with direction: horizontal=%g vertical=%g", horizontal, vertical)
	}
	marker := DefaultPen()
	marker.Tip = MarkerTip
	if marker.Radius(0) != marker.Radius(1) {
		t.Fatal("marker width changed with pressure")
	}
}

func TestEditorSpeedEraserTracksContactSpeedAndPreservesUndo(t *testing.T) {
	for _, tc := range []struct {
		name string
		dx   float64
		want float64
	}{{"slow", 1, 8}, {"fast", 100, 30}} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEditor(t)
			drawTestLine(t, e, Vec{0, 0}, Vec{200, 0})
			if err := e.SetEraserRadius(12); err != nil {
				t.Fatal(err)
			}
			if err := e.SetEraserBehavior(SpeedEraser); err != nil {
				t.Fatal(err)
			}
			if err := e.SetTool(PartialEraserTool); err != nil {
				t.Fatal(err)
			}
			input := func(kind InputKind, x, y, ms float64) {
				err := e.Pointer(PointerInput{Kind: kind, Device: Stylus, Sample: Sample{Position: Vec{x, y}, Time: ms}})
				if err != nil {
					t.Fatal(err)
				}
			}
			input(Press, 30, 0, 100)
			g := e.gesture
			input(Move, 30+tc.dx, 0, 110)
			if math.Abs(g.radius-tc.want) > 1e-9 {
				t.Fatalf("radius=%g want %g", g.radius, tc.want)
			}
			input(Release, 30+tc.dx, 0, 111)
			if !e.Document().CanUndo() || e.Document().Len() == 0 {
				t.Fatal("speed eraser failed to record reversible fragments")
			}
			e.Undo()
			if e.Document().Len() != 1 {
				t.Fatal("undo after speed erasing did not restore original stroke")
			}
		})
	}
}

func TestViewportRoundTripAnchorAndLimits(t *testing.T) {
	v := Viewport{Vec{-321, 47}, 2.3}
	p := Vec{-41, 123}
	if d := v.ScreenToWorld(v.WorldToScreen(p)).Sub(p).Length(); d > 1e-10 {
		t.Fatal(d)
	}
	anchor := Vec{125, 87}
	world := v.ScreenToWorld(anchor)
	z, err := v.ZoomAt(anchor, 2, .1, 8)
	if err != nil || z.WorldToScreen(world).Sub(anchor).Length() > 1e-10 {
		t.Fatal("anchor moved", z, err)
	}
	z, _ = z.ZoomAt(anchor, 1e10, .1, 8)
	if z.Scale != 8 {
		t.Fatal("zoom unclamped")
	}
	if _, err = v.ZoomAt(anchor, math.NaN(), .1, 8); err == nil {
		t.Fatal("invalid zoom")
	}
	fit, err := FitViewport(Rectangle(Vec{-100, -50}, Vec{100, 50}), Vec{400, 300}, 20, .1, 8)
	if err != nil || fit.WorldToScreen(Vec{}) != (Vec{200, 150}) {
		t.Fatal("fit", fit, err)
	}
}

func TestEditorModelOptionsApplyToFutureStrokes(t *testing.T) {
	e := newTestEditor(t)
	drawTestLine(t, e, Vec{0, 0}, Vec{20, 0})
	e.MarkSaved()
	before := editorBytes(t, e)
	options := e.ModelOptions()
	options.WobbleSlowMS, options.SampleRate = 22, 120
	if err := e.SetModelOptions(options); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, editorBytes(t, e)) || e.Document().Dirty() || !e.Document().CanUndo() {
		t.Fatal("model tuning changed content, savepoint or history")
	}

	pointer(t, e, Press, 30, 0, 10)
	updated := options
	updated.RetainRaw = true
	if err := e.SetModelOptions(updated); err != nil {
		t.Fatal(err)
	}
	if !e.Active() {
		t.Fatal("model tuning cancelled the in-progress stroke")
	}
	pointer(t, e, Release, 50, 0, 20)
	if e.Snapshot().StrokeAt(1).RawCount() != 0 {
		t.Fatal("new options retroactively enabled raw retention on wet ink")
	}
	drawTestLine(t, e, Vec{60, 0}, Vec{80, 0})
	if e.Snapshot().StrokeAt(2).RawCount() == 0 {
		t.Fatal("future stroke did not use raw-retention option")
	}

	pointer(t, e, Press, 90, 0, 10)
	invalid := updated
	invalid.SpringSlowMS = math.NaN()
	if err := e.SetModelOptions(invalid); err == nil {
		t.Fatal("accepted non-finite model option")
	}
	if got := e.ModelOptions(); got != updated {
		t.Fatalf("invalid update partially changed options: %+v", got)
	}
	pointer(t, e, Release, 110, 0, 20)
	if e.Snapshot().StrokeAt(3).RawCount() == 0 {
		t.Fatal("invalid tuning corrupted the active stroke")
	}
	if _, err := e.Undo(); err != nil {
		t.Fatal(err)
	}
	before = editorBytes(t, e)
	if err := e.SetModelOptions(ModelOptions{}); err != nil {
		t.Fatal(err)
	}
	if !e.Document().CanRedo() || !bytes.Equal(before, editorBytes(t, e)) {
		t.Fatal("tuning cleared redo or changed content")
	}
}
