package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/apptest"
	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
)

func TestMain(m *testing.M) { os.Exit(apptest.Run(m)) }

func newInkTester(t *testing.T) (*inkApp, *ui.Tester) {
	t.Helper()
	a, err := newInkApp()
	if err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(func() { a.view() }, 1280, 800)
	t.Cleanup(func() {
		if got := tester.Untracked(); len(got) != 0 {
			t.Errorf("untracked view reads: %v", got)
		}
		if got := tester.OwnedWrites(); len(got) != 0 {
			t.Errorf("owned render writes: %v", got)
		}
		tester.Close()
	})
	return a, tester
}

func click(t *testing.T, tester *ui.Tester, label string) {
	t.Helper()
	if err := tester.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
}

func TestInkToolbarCanvasAndNavigation(t *testing.T) {
	a, tester := newInkTester(t)
	canvas, ok := tester.Find("Ink canvas")
	if !ok {
		t.Fatal("canvas is not accessible")
	}
	from := ui.Point{X: canvas.X + 80, Y: canvas.Y + 80}
	to := ui.Point{X: canvas.X + 220, Y: canvas.Y + 125}
	tester.Drag(from, to)
	if a.editor.Document().Len() != 1 {
		t.Fatalf("mouse stroke count = %d", a.editor.Document().Len())
	}

	for _, tool := range []struct {
		label string
		want  ink.Tool
	}{
		{"Pen", ink.PenTool}, {"Highlighter", ink.HighlighterTool}, {"Whole eraser", ink.WholeEraserTool},
		{"Partial eraser", ink.PartialEraserTool}, {"Rectangle", ink.RectangleTool}, {"Lasso", ink.LassoTool}, {"Pan", ink.PanTool},
	} {
		click(t, tester, tool.label)
		if got := a.editor.Tool(); got != tool.want {
			t.Errorf("tool %q = %v, want %v", tool.label, got, tool.want)
		}
	}
	click(t, tester, "Pen")
	click(t, tester, "Blue ink")
	if got := a.editor.Brush().Color; got != (ink.Color{R: 30, G: 100, B: 220, A: 255}) {
		t.Errorf("brush color = %+v", got)
	}
	click(t, tester, "Smoothing")
	if a.editor.Brush().Smoothing != ink.SmoothingOff {
		t.Errorf("smoothing = %v", a.editor.Brush().Smoothing)
	}
	if err := tester.Focus("Brush width"); err != nil {
		t.Fatal(err)
	}
	tester.KeyPress(0, ui.KeyEnd)
	if a.editor.Brush().Width != 60 {
		t.Fatalf("brush width = %v", a.editor.Brush().Width)
	}
	if err := tester.Focus("Eraser radius"); err != nil {
		t.Fatal(err)
	}
	tester.KeyPress(0, ui.KeyEnd)
	if a.editor.EraserRadius() != 64 {
		t.Fatalf("eraser radius = %v", a.editor.EraserRadius())
	}
	if !a.editor.FingerDrawing() {
		t.Fatal("touchscreen writing must be enabled by default in the example")
	}

	click(t, tester, "Highlighter")
	tester.UsePointer(ui.PointerPen, .8)
	tester.Drag(ui.Point{X: from.X, Y: from.Y + 80}, ui.Point{X: to.X, Y: to.Y + 80})
	tester.UsePointer(ui.PointerMouse, 0)
	if a.editor.Document().Len() != 2 {
		t.Fatalf("pen stroke count = %d", a.editor.Document().Len())
	}
	marker := a.editor.Snapshot().StrokeAt(1)
	if marker.Brush().Kind != ink.Highlighter || !marker.PointAt(0).PressureKnown {
		t.Fatal("pen/highlighter input lost its brush or pressure")
	}
	click(t, tester, "Pan")
	originalView := a.editor.Viewport()
	tester.Drag(ui.Point{X: from.X + 250, Y: from.Y}, ui.Point{X: from.X + 270, Y: from.Y + 30})
	if a.editor.Viewport() == originalView || a.editor.Document().Len() != 2 {
		t.Fatal("pan did not navigate without drawing")
	}
	before := a.editor.Viewport()
	click(t, tester, "Zoom in")
	if a.editor.Viewport().Scale <= before.Scale {
		t.Error("zoom-in did not increase scale")
	}
	click(t, tester, "Zoom out")
	click(t, tester, "Reset zoom")
	if got := a.editor.Viewport(); got != ink.DefaultViewport() {
		t.Errorf("reset viewport = %+v", got)
	}
	click(t, tester, "Fit ink")
	if a.editor.Viewport().Scale <= 0 {
		t.Error("fit produced an invalid viewport")
	}
}

func TestInkFingerDrawingIsDefaultAndCanPanWhenDisabled(t *testing.T) {
	a, tester := newInkTester(t)
	if !a.editor.FingerDrawing() {
		t.Fatal("finger drawing is disabled by default")
	}
	canvas, ok := tester.Find("Ink canvas")
	if !ok {
		t.Fatal("canvas is not accessible")
	}
	from := ui.Point{X: canvas.X + 80, Y: canvas.Y + 80}
	to := ui.Point{X: canvas.X + 220, Y: canvas.Y + 125}
	tester.UsePointer(ui.PointerTouch, .5)
	tester.Drag(from, to)
	tester.UsePointer(ui.PointerMouse, 0)
	if a.editor.Document().Len() != 1 {
		t.Fatalf("touch drag wrote %d strokes, want 1", a.editor.Document().Len())
	}

	click(t, tester, "Finger drawing")
	if a.editor.FingerDrawing() {
		t.Fatal("finger drawing toggle did not switch to navigation")
	}
	viewport := a.editor.Viewport()
	canvas, ok = tester.Find("Ink canvas")
	if !ok {
		t.Fatal("canvas disappeared after changing finger behavior")
	}
	tester.UsePointer(ui.PointerTouch, .5)
	tester.Drag(ui.Point{X: canvas.X + 240, Y: canvas.Y + 100}, ui.Point{X: canvas.X + 270, Y: canvas.Y + 140})
	tester.UsePointer(ui.PointerMouse, 0)
	if a.editor.Document().Len() != 1 || a.editor.Viewport() == viewport {
		t.Fatal("disabled finger drawing should pan without adding a stroke")
	}
}

func TestInkSelectionDeleteUndoAndRedo(t *testing.T) {
	a, tester := newInkTester(t)
	stroke, err := ink.NewStroke(1, 1, ink.DefaultPen(), []ink.Point{
		{Sample: ink.Sample{Position: ink.Vec{X: 40, Y: 40}, Pressure: .5, PressureKnown: true}, Radius: 2},
		{Sample: ink.Sample{Position: ink.Vec{X: 180, Y: 40}, Time: 10, Pressure: .5, PressureKnown: true}, Radius: 2},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.editor.Append(stroke); err != nil {
		t.Fatal(err)
	}
	canvas, ok := tester.Find("Ink canvas")
	if !ok {
		t.Fatal("canvas is not accessible")
	}
	click(t, tester, "Rectangle")
	// Crossing rectangle selection is a real canvas gesture, not a direct
	// state mutation in the test.
	tester.Drag(ui.Point{X: canvas.X + 25, Y: canvas.Y + 25}, ui.Point{X: canvas.X + 200, Y: canvas.Y + 60})
	if a.editor.State().SelectionCount == 0 {
		t.Fatal("rectangle gesture selected no ink")
	}
	click(t, tester, "Delete")
	if a.editor.Document().Len() != 0 {
		t.Fatalf("delete left %d strokes", a.editor.Document().Len())
	}
	click(t, tester, "Undo")
	if a.editor.Document().Len() != 1 {
		t.Fatal("undo did not restore selected stroke")
	}
	click(t, tester, "Redo")
	if a.editor.Document().Len() != 0 {
		t.Fatal("redo did not remove selected stroke")
	}
	click(t, tester, "Undo")
	click(t, tester, "Lasso")
	tester.PressButton(ui.Point{X: canvas.X + 20, Y: canvas.Y + 15}, 0, 1)
	tester.MoveTo(ui.Point{X: canvas.X + 210, Y: canvas.Y + 15})
	tester.MoveTo(ui.Point{X: canvas.X + 210, Y: canvas.Y + 70})
	tester.MoveTo(ui.Point{X: canvas.X + 20, Y: canvas.Y + 70})
	tester.ReleaseButton(ui.Point{X: canvas.X + 20, Y: canvas.Y + 15}, 0)
	if a.editor.State().SelectionCount != 1 {
		t.Fatal("lasso gesture did not select restored ink")
	}
}

func TestInkPathOpenSaveNewAndDirtyPrompt(t *testing.T) {
	a, tester := newInkTester(t)
	path := filepath.Join(t.TempDir(), "drawing.myink")
	if err := tester.Focus("File path"); err != nil {
		t.Fatal(err)
	}
	tester.Type(path)
	click(t, tester, "Pen")
	canvas, ok := tester.Find("Ink canvas")
	if !ok {
		t.Fatal("canvas is not accessible")
	}
	tester.Drag(ui.Point{X: canvas.X + 70, Y: canvas.Y + 90}, ui.Point{X: canvas.X + 160, Y: canvas.Y + 125})
	click(t, tester, "Save")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("save did not create file: %v", err)
	}
	if a.editor.Document().Dirty() {
		t.Fatal("successful save did not mark document saved")
	}
	if _, err := a.editor.Document().Clear(); err != nil {
		t.Fatal(err)
	}
	click(t, tester, "Open")
	click(t, tester, "Discard")
	if a.editor.Document().Len() != 1 {
		t.Fatal("open did not restore saved stroke")
	}
	if a.currentPath != path {
		t.Fatalf("current path = %q", a.currentPath)
	}

	// New asks before discarding dirty ink. Cancel preserves both content and path.
	if _, err := a.editor.Clear(); err != nil {
		t.Fatal(err)
	}
	click(t, tester, "New")
	click(t, tester, "Cancel")
	if a.editor.Document().Len() != 0 || a.currentPath != path {
		t.Fatal("cancel changed document or path")
	}

	// A newly drawn stroke makes New dirty; explicit discard clears it and path.
	canvas, _ = tester.Find("Ink canvas")
	tester.Drag(ui.Point{X: canvas.X + 80, Y: canvas.Y + 80}, ui.Point{X: canvas.X + 150, Y: canvas.Y + 90})
	click(t, tester, "New")
	click(t, tester, "Discard")
	if a.editor.Document().Len() != 0 || a.currentPath != "" {
		t.Fatal("discard did not start a new document")
	}
}

func setPath(t *testing.T, tester *ui.Tester, path string) {
	t.Helper()
	if err := tester.Focus("File path"); err != nil {
		t.Fatal(err)
	}
	tester.KeyPress(ui.Cmd, ui.KeyA)
	tester.Type(path)
}

func drawTestLine(t *testing.T, tester *ui.Tester) {
	t.Helper()
	click(t, tester, "Pen")
	canvas, ok := tester.Find("Ink canvas")
	if !ok {
		t.Fatal("canvas is not accessible")
	}
	tester.Drag(ui.Point{X: canvas.X + 80, Y: canvas.Y + 100}, ui.Point{X: canvas.X + 220, Y: canvas.Y + 100})
}

func encodedEditor(t *testing.T, a *inkApp) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := ink.Encode(&buf, a.editor.Snapshot()); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestInkSelectionMoveScaleRotateAndCancel(t *testing.T) {
	a, tester := newInkTester(t)
	drawTestLine(t, tester)
	click(t, tester, "Rectangle")
	canvas, _ := tester.Find("Ink canvas")
	tester.Drag(ui.Point{X: canvas.X + 60, Y: canvas.Y + 80}, ui.Point{X: canvas.X + 240, Y: canvas.Y + 120})
	if a.editor.State().SelectionCount != 1 {
		t.Fatal("rectangle did not select stroke")
	}
	before := a.editor.SelectionBounds()
	// Drag the selected visible ink away from the small corner handles.
	tester.Drag(ui.Point{X: canvas.X + 150, Y: canvas.Y + 100}, ui.Point{X: canvas.X + 175, Y: canvas.Y + 130})
	moved := a.editor.SelectionBounds()
	if moved == before {
		t.Fatal("selection move left geometry unchanged")
	}
	click(t, tester, "Undo")
	if a.editor.Snapshot().StrokeAt(0).Bounds() != before {
		t.Fatal("undo did not restore original geometry")
	}
	// Select again because restored stroke identity may have pruned selection.
	tester.Drag(ui.Point{X: canvas.X + 60, Y: canvas.Y + 80}, ui.Point{X: canvas.X + 240, Y: canvas.Y + 120})
	handles, ok := a.editor.SelectionHandles()
	if !ok {
		t.Fatal("selection handles are missing")
	}
	corner := ui.Point{X: canvas.X + float32(handles[2].X), Y: canvas.Y + float32(handles[2].Y)}
	tester.Drag(corner, ui.Point{X: corner.X + 50, Y: corner.Y + 30})
	if a.editor.SelectionBounds() == before {
		t.Fatal("corner scaling left geometry unchanged")
	}
	handles, ok = a.editor.SelectionHandles()
	if !ok {
		t.Fatal("scaled selection handles are missing")
	}
	rotation := ui.Point{X: canvas.X + float32(handles[4].X), Y: canvas.Y + float32(handles[4].Y)}
	preRotate := encodedEditor(t, a)
	tester.Drag(rotation, ui.Point{X: rotation.X + 70, Y: rotation.Y + 20})
	if bytes.Equal(preRotate, encodedEditor(t, a)) {
		t.Fatal("rotation left ink unchanged")
	}
	stable := encodedEditor(t, a)
	handles, _ = a.editor.SelectionHandles()
	corner = ui.Point{X: canvas.X + float32(handles[0].X), Y: canvas.Y + float32(handles[0].Y)}
	tester.PressButton(corner, 0, 1)
	tester.MoveTo(ui.Point{X: corner.X - 30, Y: corner.Y - 20})
	tester.KeyPress(0, ui.KeyEscape)
	tester.ReleaseButton(corner, 0)
	if !bytes.Equal(stable, encodedEditor(t, a)) {
		t.Fatal("Escape committed a transform preview")
	}
}

func TestInkEraserToolsEditAndUndo(t *testing.T) {
	a, tester := newInkTester(t)
	drawTestLine(t, tester)
	canvas, _ := tester.Find("Ink canvas")
	original := encodedEditor(t, a)
	click(t, tester, "Partial eraser")
	tester.Drag(ui.Point{X: canvas.X + 150, Y: canvas.Y + 70}, ui.Point{X: canvas.X + 150, Y: canvas.Y + 130})
	if bytes.Equal(original, encodedEditor(t, a)) {
		t.Fatal("partial eraser did not change crossed ink")
	}
	if a.editor.Document().Len() != 2 {
		t.Fatalf("partial eraser produced %d strokes, want two remnants", a.editor.Document().Len())
	}
	click(t, tester, "Undo")
	if !bytes.Equal(original, encodedEditor(t, a)) {
		t.Fatal("erase undo did not restore ink exactly")
	}
	click(t, tester, "Whole eraser")
	tester.ClickAt(ui.Point{X: canvas.X + 150, Y: canvas.Y + 100})
	if a.editor.Document().Len() != 0 {
		t.Fatal("whole eraser left crossed stroke")
	}
	click(t, tester, "Undo")
	if !bytes.Equal(original, encodedEditor(t, a)) {
		t.Fatal("whole erase undo did not restore ink")
	}
}

func TestInkDirtySaveCancellationFailureAndSuccess(t *testing.T) {
	apptest.Reset()
	a, tester := newInkTester(t)
	drawTestLine(t, tester)
	original := encodedEditor(t, a)
	click(t, tester, "New")
	apptest.AnswerSave("")
	click(t, tester, "Save")
	if !bytes.Equal(original, encodedEditor(t, a)) || !a.editor.Document().Dirty() {
		t.Fatal("save cancellation discarded dirty ink")
	}
	if a.currentPath != "" || a.path.Peek() != "" {
		t.Fatal("save cancellation changed path")
	}
	bad := filepath.Join(t.TempDir(), "missing", "drawing.myink")
	setPath(t, tester, bad)
	click(t, tester, "New")
	click(t, tester, "Save")
	if !bytes.Equal(original, encodedEditor(t, a)) || !a.editor.Document().Dirty() {
		t.Fatal("save failure discarded dirty ink")
	}
	if a.path.Peek() != bad || a.errorText.Peek() == "" {
		t.Fatal("save failure lost path or visible error")
	}
	good := filepath.Join(t.TempDir(), "saved.myink")
	setPath(t, tester, good)
	click(t, tester, "New")
	click(t, tester, "Save")
	if a.editor.Document().Len() != 0 || a.editor.Document().Dirty() || a.currentPath != "" {
		t.Fatal("successful prompted save did not continue New")
	}
	saved, err := loadInk(good)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Len() != 1 {
		t.Fatal("prompt saved the wrong document")
	}
}

func TestInkNativePickersAndFailedDecode(t *testing.T) {
	apptest.Reset()
	a, tester := newInkTester(t)
	drawTestLine(t, tester)
	path := filepath.Join(t.TempDir(), "picked.myink")
	apptest.AnswerSave(path)
	click(t, tester, "Save")
	if a.currentPath != path || a.editor.Document().Dirty() {
		t.Fatal("native save did not record savepoint/path")
	}
	click(t, tester, "New")
	apptest.AnswerOpen([]string{path})
	click(t, tester, "Open")
	if a.editor.Document().Len() != 1 || a.currentPath != path {
		t.Fatal("native open did not restore saved ink")
	}
	original := encodedEditor(t, a)
	bad := filepath.Join(t.TempDir(), "corrupt.myink")
	if err := os.WriteFile(bad, []byte("not an ink document"), 0600); err != nil {
		t.Fatal(err)
	}
	setPath(t, tester, bad)
	click(t, tester, "Open")
	if !bytes.Equal(original, encodedEditor(t, a)) || a.currentPath != path || a.path.Peek() != path {
		t.Fatal("failed decode changed document/path")
	}
	if a.errorText.Peek() == "" {
		t.Fatal("failed decode did not show an error")
	}
	if _, ok := tester.AccessByRole(ui.RoleAlert, ""); !ok {
		t.Fatal("error is not exposed as an accessible alert")
	}
	// Delete remains a text-editing action when the file field has focus.
	setPath(t, tester, "abc")
	tester.KeyPress(0, ui.KeyHome)
	tester.KeyPress(0, ui.KeyDelete)
	if a.path.Peek() != "bc" || !bytes.Equal(original, encodedEditor(t, a)) {
		t.Fatal("Delete in file field edited ink instead of text")
	}
}

func TestInkFailedOpenKeepsDocumentAndPath(t *testing.T) {
	a, tester := newInkTester(t)
	missing := filepath.Join(t.TempDir(), "missing.myink")
	setPath(t, tester, missing)
	stroke, err := ink.NewStroke(1, 1, ink.DefaultPen(), []ink.Point{{Sample: ink.Sample{Position: ink.Vec{X: 1, Y: 1}}, Radius: 2}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.editor.Append(stroke); err != nil {
		t.Fatal(err)
	}
	click(t, tester, "Open")
	click(t, tester, "Discard")
	if a.editor.Document().Len() != 1 {
		t.Fatal("failed open replaced existing content")
	}
	if a.currentPath != "" {
		t.Fatalf("failed open changed current path to %q", a.currentPath)
	}
	if a.errorText.Peek() == "" {
		t.Fatal("failed open was not reported visibly")
	}
}
