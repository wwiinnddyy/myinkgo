package myinkui

import (
	"bytes"
	"image"
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
)

func renderEditor(t *testing.T) *ink.Editor {
	t.Helper()
	e, err := ink.NewEditor(ink.Snapshot{}, ink.EditorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return e
}
func renderBrush() ink.Brush {
	b := ink.DefaultHighlighter()
	b.Smoothing = ink.SmoothingOff
	b.Color = ink.Color{R: 200, G: 80, B: 20, A: 128}
	b.Width = 20
	return b
}
func renderTester(t *testing.T, e *ink.Editor, stats *Stats, options Options, w, h float32) *ui.Tester {
	t.Helper()
	options.Stats = stats
	clock := 0.0
	if options.Clock == nil {
		options.Clock = func() float64 { clock += 4; return clock }
	}
	tt := ui.NewTester(func() { CanvasWithOptions(e, options, s.Background(s.RGB(255, 255, 255))) }, w, h)
	t.Cleanup(tt.Close)
	return tt
}
func pixelRGB(img *image.RGBA, x, y int) [3]int {
	c := img.RGBAAt(x, y)
	return [3]int{int(c.R), int(c.G), int(c.B)}
}
func coatRGB(b ink.Brush, coats int) [3]int {
	out := [3]float64{255, 255, 255}
	c := [3]float64{float64(b.Color.R), float64(b.Color.G), float64(b.Color.B)}
	a := float64(b.Color.A) / 255
	for range coats {
		for i := range out {
			out[i] = c[i]*a + out[i]*(1-a)
		}
	}
	return [3]int{int(math.Round(out[0])), int(math.Round(out[1])), int(math.Round(out[2]))}
}
func assertRGB(t *testing.T, got, want [3]int) {
	t.Helper()
	for i := range got {
		if d := got[i] - want[i]; d < -3 || d > 3 {
			t.Fatalf("pixel %v, want %v", got, want)
		}
	}
}
func drawCross(tt *ui.Tester, release bool) {
	tt.UsePointer(ui.PointerPen, .7)
	tt.PressButton(ui.Point{X: 40, Y: 40}, 0, 1)
	tt.MoveTo(ui.Point{X: 160, Y: 160})
	tt.MoveTo(ui.Point{X: 40, Y: 160})
	tt.MoveTo(ui.Point{X: 160, Y: 40})
	if release {
		tt.ReleaseButton(ui.Point{X: 160, Y: 40}, 0)
	}
}
func TestCombinedRenderMatchesSeparatedDryInk(t *testing.T) {
	brush := renderBrush()
	stroke, err := ink.NewStroke(1, 1, brush, []ink.Point{
		{Sample: ink.Sample{Position: ink.Vec{X: 30, Y: 45}, Time: 0, Pressure: .8, PressureKnown: true}, Radius: 10},
		{Sample: ink.Sample{Position: ink.Vec{X: 180, Y: 140}, Time: 10, Pressure: .8, PressureKnown: true}, Radius: 10},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := ink.NewSnapshot([]*ink.Stroke{stroke})
	if err != nil {
		t.Fatal(err)
	}
	var separated, combined []byte
	for _, mode := range []RenderMode{RenderWetDrySeparated, RenderCombined} {
		e, err := ink.NewEditor(snapshot, ink.EditorOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var stats Stats
		tt := renderTester(t, e, &stats, Options{RenderMode: mode}, 220, 210)
		image := tt.Image()
		if mode == RenderWetDrySeparated {
			separated = append([]byte(nil), image.Pix...)
		} else {
			combined = append([]byte(nil), image.Pix...)
			if stats.CombinedRedraws == 0 {
				t.Fatal("combined mode did not execute its retained draw layer")
			}
		}
	}
	if !bytes.Equal(separated, combined) {
		t.Fatal("combined and separated render modes produced different dry pixels")
	}
}

func TestHighlighterUnionAndSingleFrameHandoff(t *testing.T) {
	e := renderEditor(t)
	b := renderBrush()
	e.SetBrush(b)
	e.SetTool(ink.HighlighterTool)
	var stats Stats
	tt := renderTester(t, e, &stats, Options{}, 220, 210)
	drawCross(tt, false)
	wet := tt.Image()
	assertRGB(t, pixelRGB(wet, 100, 100), coatRGB(b, 1))
	assertRGB(t, pixelRGB(wet, 75, 75), coatRGB(b, 1))
	if e.Document().Len() != 0 {
		t.Fatal("wet stroke committed early")
	}
	tt.ReleaseButton(ui.Point{X: 160, Y: 40}, 0)
	dry := tt.Image()
	if e.Document().Len() != 1 || e.ActiveBuilder() != nil {
		t.Fatal("release incomplete")
	}
	assertRGB(t, pixelRGB(dry, 100, 100), coatRGB(b, 1))
	assertRGB(t, pixelRGB(dry, 75, 75), coatRGB(b, 1))
	// Compare coverage away from the independent constant-radius boundary.
	segs := [][2]ink.Vec{{{X: 40, Y: 40}, {X: 160, Y: 160}}, {{X: 160, Y: 160}, {X: 40, Y: 160}}, {{X: 40, Y: 160}, {X: 160, Y: 40}}}
	for y := 20; y < 185; y++ {
		for x := 20; x < 185; x++ {
			p := ink.Vec{X: float64(x) + .5, Y: float64(y) + .5}
			d := math.Inf(1)
			for _, ab := range segs {
				v := ab[1].Sub(ab[0])
				u := math.Max(0, math.Min(1, p.Sub(ab[0]).Dot(v)/v.Dot(v)))
				d = math.Min(d, p.Sub(ab[0].Add(v.Mul(u))).Length())
			}
			if math.Abs(d-10) > 1.25 {
				a, z := pixelRGB(wet, x, y), pixelRGB(dry, x, y)
				for i := range a {
					if math.Abs(float64(a[i]-z[i])) > 4 {
						t.Fatalf("wet/dry mismatch away from AA boundary at %d,%d: %v vs %v", x, y, a, z)
					}
				}
			}
		}
	}
	// A different original stroke is a second coat, even with identical style.
	tt.PressButton(ui.Point{X: 40, Y: 100}, 0, 1)
	tt.MoveTo(ui.Point{X: 160, Y: 100})
	tt.ReleaseButton(ui.Point{X: 160, Y: 100}, 0)
	assertRGB(t, pixelRGB(tt.Image(), 100, 100), coatRGB(b, 2))
	if stats.WetBytes != 0 {
		t.Fatal("handoff retained wet raster ownership", stats)
	}
}
func TestFragmentPaintGroupSelectionTransformSaveLoad(t *testing.T) {
	e := renderEditor(t)
	b := renderBrush()
	e.SetBrush(b)
	e.SetTool(ink.HighlighterTool)
	var stats Stats
	tt := renderTester(t, e, &stats, Options{}, 220, 210)
	drawCross(tt, true)
	original := tt.Image()
	e.SetTool(ink.PartialEraserTool)
	e.SetEraserRadius(3)
	tt.PressButton(ui.Point{X: 60, Y: 20}, 0, 1)
	tt.MoveTo(ui.Point{X: 60, Y: 180})
	tt.ReleaseButton(ui.Point{X: 60, Y: 180}, 0)
	if e.Document().Len() < 3 {
		t.Fatal("expected editable fragments", e.Document().Len())
	}
	assertRGB(t, pixelRGB(tt.Image(), 100, 100), coatRGB(b, 1))
	snapshot := e.Snapshot()
	group := snapshot.StrokeAt(0).PaintGroup()
	for stroke := range snapshot.Strokes() {
		if stroke.PaintGroup() != group {
			t.Fatal("erasure lost original coat")
		}
	}
	// Selecting and previewing may not paint translucent ink a second time.
	id := snapshot.StrokeAt(1).ID()
	if err := e.SetSelection([]ink.StrokeID{id}, false); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	assertRGB(t, pixelRGB(tt.Image(), 100, 100), coatRGB(b, 1))
	if _, err := e.TransformSelection(ink.Transform{Translation: ink.Vec{X: 2}, Scale: 1}); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	assertRGB(t, pixelRGB(tt.Image(), 101, 100), coatRGB(b, 1))
	var encoded bytes.Buffer
	if err := ink.Encode(&encoded, e.Snapshot()); err != nil {
		t.Fatal(err)
	}
	loaded, err := ink.Decode(bytes.NewReader(encoded.Bytes()), ink.DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err = e.Load(loaded); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	assertRGB(t, pixelRGB(tt.Image(), 101, 100), coatRGB(b, 1))
	if len(e.SelectionIDs()) != 0 || e.Document().CanUndo() {
		t.Fatal("loaded transient selection/history")
	}
	// Restore the original document in one operation and independently compare ink.
	if err = e.Load(ink.Snapshot{}); err != nil {
		t.Fatal(err)
	}
	e.SetTool(ink.HighlighterTool)
	drawCross(tt, true)
	assertRGB(t, pixelRGB(original, 100, 100), pixelRGB(tt.Image(), 100, 100))
}
func TestNegativeTilesDPIAndCacheEviction(t *testing.T) {
	e := renderEditor(t)
	b := renderBrush()
	pts := []ink.Point{{Sample: ink.Sample{Position: ink.Vec{X: -400}, Time: 0}, Radius: 10}, {Sample: ink.Sample{Position: ink.Vec{X: 400}, Time: 1}, Radius: 10}}
	stroke, err := ink.NewStroke(1, 1, b, pts, nil)
	if err != nil {
		t.Fatal(err)
	}
	e.Append(stroke)
	v := ink.Viewport{Translation: ink.Vec{X: 300.25, Y: 100.25}, Scale: 1.3}
	e.SetViewport(v)
	var stats Stats
	tt := renderTester(t, e, &stats, Options{DryCacheBytes: 1}, 700, 220)
	first := tt.Image()
	for _, x := range []int{30, 298, 299, 300, 301, 302, 631, 632, 633, 634, 680} {
		assertRGB(t, pixelRGB(first, x, 100), coatRGB(b, 1))
	}
	if stats.DryOverage <= 0 {
		t.Fatal("visible cache overage not reported", stats)
	}
	var before bytes.Buffer
	ink.Encode(&before, e.Snapshot())
	tt.SetScale(2)
	for _, x := range []int{100, 599, 600, 601, 1265, 1266} {
		assertRGB(t, pixelRGB(tt.Image(), x, 200), coatRGB(b, 1))
	}
	var after bytes.Buffer
	ink.Encode(&after, e.Snapshot())
	if !bytes.Equal(before.Bytes(), after.Bytes()) {
		t.Fatal("DPI changed document")
	}
	e.Pan(ink.Vec{X: 10000, Y: 10000})
	tt.Frame()
	if stats.DryBytes != 0 {
		t.Fatal("offscreen cache target did not evict textures", stats)
	}
	e.SetViewport(v)
	tt.Frame()
	assertRGB(t, pixelRGB(tt.Image(), 600, 200), coatRGB(b, 1))
	if stats.DryTileBuilds < 2 {
		t.Fatal("did not rebuild evicted ink")
	}
}
func TestWetWorkIndependentOfUnrelatedDryInkAndIdle(t *testing.T) {
	type work struct {
		points uint64
		builds uint64
	}
	run := func(count int) work {
		strokes := make([]*ink.Stroke, 0, count)
		for i := 0; i < count; i++ {
			p := ink.Point{Sample: ink.Sample{Position: ink.Vec{X: 10000 + float64(i%64)*10, Y: 10000 + float64(i/64)*10}}, Radius: 2}
			st, err := ink.NewStroke(ink.StrokeID(i+1), ink.PaintGroupID(i+1), ink.DefaultPen(), []ink.Point{p}, nil)
			if err != nil {
				t.Fatal(err)
			}
			strokes = append(strokes, st)
		}
		snapshot, err := ink.NewSnapshot(strokes)
		if err != nil {
			t.Fatal(err)
		}
		e, err := ink.NewEditor(snapshot, ink.EditorOptions{})
		if err != nil {
			t.Fatal(err)
		}
		b := ink.DefaultPen()
		b.Smoothing = ink.SmoothingOff
		e.SetBrush(b)
		var stats Stats
		tt := renderTester(t, e, &stats, Options{}, 320, 220)
		tt.UsePointer(ui.PointerPen, .5)
		tt.PressButton(ui.Point{X: 30, Y: 70}, 0, 1)
		base := tt.Stats()
		dryBuilds := stats.DryTileBuilds
		points := stats.WetInputPoints
		for i := 1; i <= 12; i++ {
			tt.MoveTo(ui.Point{X: 30 + float32(i)*10, Y: 70 + float32(i%3)})
		}
		last := tt.Stats()
		if last.Made != base.Made || last.Measured != base.Measured || last.Arranged != base.Arranged || last.Shaped != base.Shaped {
			t.Fatalf("ink sample rebuilt/layout/shaped view: before %+v after %+v", base, last)
		}
		if stats.DryTileBuilds != dryBuilds {
			t.Fatal("wet update rebuilt dry tile")
		}
		got := work{stats.WetInputPoints - points, stats.WetSpanBuilds}
		tt.ReleaseButton(ui.Point{X: 150, Y: 70}, 0)
		settled := stats
		for range 3 {
			tt.Frame()
		}
		if stats.RepaintRequests != settled.RepaintRequests || stats.DryTileBuilds != settled.DryTileBuilds || stats.WetTileBuilds != settled.WetTileBuilds || tt.Timers() != 0 {
			t.Fatal("idle scheduled ink work", settled, stats)
		}
		return got
	}
	a, z := run(0), run(2048)
	if a != z {
		t.Fatal("unrelated dry content grew wet work", a, z)
	}
}
