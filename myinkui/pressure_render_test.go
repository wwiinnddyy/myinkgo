package myinkui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
)

func TestPressureGeometryOpacityAndPreviewCancellation(t *testing.T) {
	e := renderEditor(t)
	b := ink.DefaultPen()
	b.Width = 16
	b.Smoothing = ink.SmoothingOff
	b.Color = ink.Color{R: 30, G: 80, B: 150, A: 128}
	if err := e.SetBrush(b); err != nil {
		t.Fatal(err)
	}
	var stats Stats
	tt := renderTester(t, e, &stats, Options{WetCacheBytes: 1}, 270, 200)
	tt.UsePointer(ui.PointerPen, .1)
	tt.PressButton(ui.Point{X: 35, Y: 80}, 0, 1)
	tt.UsePointer(ui.PointerPen, .9)
	tt.MoveTo(ui.Point{X: 120, Y: 80})
	tt.UsePointer(ui.PointerPen, .4)
	tt.MoveTo(ui.Point{X: 210, Y: 130})
	wet := tt.Image()
	assertRGB(t, pixelRGB(wet, 120, 85), coatRGB(b, 1))
	assertRGB(t, pixelRGB(wet, 35, 80), coatRGB(b, 1))
	assertRGB(t, pixelRGB(wet, 35, 87), [3]int{255, 255, 255})
	if stats.WetOverage <= 0 {
		t.Fatal("visible wet cache overage not reported", stats)
	}
	tt.ReleaseButton(ui.Point{X: 210, Y: 130}, 0)
	dry := tt.Image()
	changed, inkPixels := 0, 0
	for y := 55; y < 155; y++ {
		for x := 20; x < 230; x++ {
			a, z := pixelRGB(wet, x, y), pixelRGB(dry, x, y)
			if a != [3]int{255, 255, 255} {
				inkPixels++
			}
			different := false
			for i := range a {
				if a[i]-z[i] > 5 || z[i]-a[i] > 5 {
					different = true
				}
			}
			if different {
				changed++
			}
		}
	}
	if changed > inkPixels/50+4 {
		t.Fatalf("pressure handoff changed %d/%d pixels beyond edge tolerance", changed, inkPixels)
	}
	if stats.WetBytes != 0 {
		t.Fatal("finished pressure stroke retained wet resources")
	}
	// A transaction can be visually destructive while the saved document remains
	// unchanged; cancellation must restore exactly the committed CPU coverage.
	e.SetTool(ink.PartialEraserTool)
	e.SetEraserRadius(10)
	tt.PressButton(ui.Point{X: 120, Y: 50}, 0, 1)
	tt.MoveTo(ui.Point{X: 120, Y: 110})
	assertRGB(t, pixelRGB(tt.Image(), 120, 80), [3]int{255, 255, 255})
	tt.CancelPress()
	assertRGB(t, pixelRGB(tt.Image(), 120, 80), pixelRGB(dry, 120, 80))
	if e.Document().Len() != 1 {
		t.Fatal("cancel committed erase")
	}
}
