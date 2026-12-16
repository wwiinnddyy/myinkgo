package myinkui

import (
	"testing"

	ink "github.com/wwiinnddyy/myinkgo"
)

func TestLongDryStrokeCompilesOnlyLocalGeometrySpans(t *testing.T) {
	e := renderEditor(t)
	b := renderBrush()
	points := make([]ink.Point, 2001)
	for i := range points {
		points[i] = ink.Point{Sample: ink.Sample{Position: ink.Vec{X: -50000 + float64(i)*50, Y: 80}, Time: float64(i)}, Radius: 10}
	}
	stroke, err := ink.NewStroke(1, 1, b, points, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.Append(stroke); err != nil {
		t.Fatal(err)
	}
	// Start inside a tile interval: translating across world zero legitimately
	// introduces another prefetch column, even when the visible ink is unchanged.
	if err = e.SetViewport(ink.Viewport{Translation: ink.Vec{X: 80}, Scale: 1}); err != nil {
		t.Fatal(err)
	}
	var stats Stats
	tt := renderTester(t, e, &stats, Options{}, 180, 160)
	assertRGB(t, pixelRGB(tt.Image(), 90, 80), coatRGB(b, 1))
	if stats.DryGeometryPoints == 0 || stats.DryGeometryPoints >= uint64(len(points)) {
		t.Fatalf("small viewport compiled the historical prefix: %d of %d points", stats.DryGeometryPoints, len(points))
	}
	built := stats.DryTileBuilds
	compiled := stats.DryGeometryPoints
	if err = e.Pan(ink.Vec{X: 5}); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if stats.DryTileBuilds != built || stats.DryGeometryPoints != compiled {
		t.Fatal("translation rebuilt existing world tiles")
	}
}
