package myinkui

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
)

// A cold path atlas can make MyGo retry Draw before accepting its frame.
// Retaining the first attempt's incomplete canvas scene must not lose ink.
func TestRetainedTilesSurvivePathAtlasFrameRetry(t *testing.T) {
	e := tileTestEditor(t)
	b := ink.DefaultHighlighter()
	b.Color = ink.Color{R: 200, G: 80, B: 20, A: 128}
	stroke, err := ink.NewStroke(1, 1, b, []ink.Point{tileTestPoint(-400, 0, 10), tileTestPoint(400, 0, 10)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	e.Append(stroke)
	e.SetViewport(ink.Viewport{Translation: ink.Vec{X: 300.25, Y: 100.25}, Scale: 1.3})
	r := newRenderer(e, Options{})
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(r.dryPaint)
	}, 700, 220)
	defer tt.Close()
	image := tt.Image()
	for _, x := range []int{30, 299, 300, 301, 632, 633, 680} {
		c := image.RGBAAt(x, 100)
		if c.R < 225 || c.R > 229 || c.G < 165 || c.G > 169 || c.B < 135 || c.B > 139 {
			t.Fatalf("retained tile at %d lost its accepted mask: %v", x, c)
		}
	}
}

func TestDryCompilationUsesIndexedImmutableSpans(t *testing.T) {
	r := newRenderer(tileTestEditor(t), Options{})
	points := make([]ink.Point, 2001)
	for i := range points {
		points[i] = tileTestPoint(float64(i)*50-50000, 80, 10)
	}
	s, err := ink.NewStroke(1, 1, ink.DefaultHighlighter(), points, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !r.appendDryStroke(s, ink.Cell{}, tileRect(ink.Cell{}, 1)) {
		t.Fatal("span query lost crossing ink")
	}
	g := r.dryGeometry[s.Revision()]
	if g == nil || r.stats.DryGeometryPoints == 0 || r.stats.DryGeometryPoints >= uint64(len(points)) {
		t.Fatal("dry compilation scanned the entire historical stroke", r.stats.DryGeometryPoints)
	}
	for _, span := range g.spans {
		if span.Last-span.First > spanSegments {
			t.Fatal("unbounded immutable span", span)
		}
	}
	r.path.Reset()
	r.appendDryStroke(s, ink.Cell{X: 1}, tileRect(ink.Cell{X: 1}, 1))
	if r.dryGeometry[s.Revision()] != g {
		t.Fatal("immutable geometry index was rebuilt per tile")
	}
	r.update(ink.Update{Dry: true, Change: ink.Change{Before: []*ink.Stroke{s}}})
	if r.dryGeometry[s.Revision()] != nil {
		t.Fatal("obsolete geometry revision retained")
	}
}

func tileTestEditor(t *testing.T) *ink.Editor {
	t.Helper()
	e, err := ink.NewEditor(ink.Snapshot{}, ink.EditorOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return e
}
func tileTestPoint(x, y, radius float64) ink.Point {
	return ink.Point{Sample: ink.Sample{Position: ink.Vec{X: x, Y: y}}, Radius: radius}
}

func TestTileFloorAndDensityCap(t *testing.T) {
	for _, test := range []struct {
		position ink.Vec
		want     ink.Cell
	}{
		{ink.Vec{X: -.01, Y: -256.01}, ink.Cell{X: -1, Y: -2}},
		{ink.Vec{X: -256, Y: 256}, ink.Cell{X: -1, Y: 1}},
	} {
		if got := ink.CellAt(test.position, tileDIP); got != test.want {
			t.Fatalf("floor cell: got %v, want %v", got, test.want)
		}
	}
	for _, test := range []struct{ scale, want float64 }{
		{.1, .125}, {.5, .5}, {1, 1}, {1.3, 2}, {2.01, 4}, {64, 4}, {.0001, 1.0 / 256},
	} {
		got := densityBucket(test.scale)
		if got != test.want || tilePixels(got) > 1028 {
			t.Fatalf("density %g: got %g, pixels %d", test.scale, got, tilePixels(got))
		}
	}
	clip := tileRect(ink.Cell{X: -1, Y: -1}, 2)
	if clip.Min != (ink.Vec{X: -257, Y: -257}) || clip.Max != (ink.Vec{X: 1, Y: 1}) {
		t.Fatal("negative padded tile", clip)
	}
}

func TestDryInvalidationUsesSegmentFootprints(t *testing.T) {
	e := tileTestEditor(t)
	r := newRenderer(e, Options{})
	near := &dryTile{generation: 7}
	far := &dryTile{generation: 11}
	// The diagonal's bounding rectangle contains far, but the ink does not.
	r.dry[tileKey{ink.Cell{X: -1, Y: -1}, 1}] = near
	r.dry[tileKey{ink.Cell{X: 0, Y: 3}, 1}] = far
	stroke, err := ink.NewStroke(1, 1, ink.DefaultPen(), []ink.Point{tileTestPoint(-100, -100, 2), tileTestPoint(1100, 1100, 2)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.update(ink.Update{Dry: true, Change: ink.Change{After: []*ink.Stroke{stroke}}})
	if !near.dirty || near.generation <= 7 {
		t.Fatal("intersected negative cell was not invalidated")
	}
	if far.dirty || far.generation != 11 {
		t.Fatal("unrelated diagonal bounding-box cell was invalidated")
	}
	near.dirty = false
	// Old positions matter just as much as inserted positions during a move.
	r.update(ink.Update{Dry: true, Change: ink.Change{Before: []*ink.Stroke{stroke}}})
	if !near.dirty {
		t.Fatal("old ink footprint was not invalidated")
	}
	r.update(ink.Update{Reset: true})
	if len(r.dry) != 0 {
		t.Fatal("document replacement kept stale generations")
	}
}

func TestTileEvictionAccountsWholeWetDependencies(t *testing.T) {
	r := newRenderer(tileTestEditor(t), Options{DryCacheBytes: 1, WetCacheBytes: 1})
	n := tilePixels(1)
	visible := &dryTile{canvas: ui.NewCanvas(n, n), bytes: canvasBytes(1), visible: true, used: 2}
	hidden := &dryTile{canvas: ui.NewCanvas(n, n), bytes: canvasBytes(1), used: 1}
	r.dry[tileKey{ink.Cell{}, 1}] = visible
	r.dry[tileKey{ink.Cell{X: 9}, 1}] = hidden
	r.evictDry()
	if len(r.dry) != 1 || r.stats.DryBytes != visible.bytes || r.stats.DryOverage != visible.bytes-1 {
		t.Fatal("visible dry ink was dropped or its overage hidden", r.stats)
	}
	visible.visible = false
	r.evictDry()
	if r.stats.DryBytes != 0 || r.stats.DryTiles != 0 {
		t.Fatal("offscreen dry resources survived eviction", r.stats)
	}
	spanBytes := canvasBytes(1) + maskBytes(1)
	wet := &wetTile{canvas: ui.NewCanvas(n, n), bytes: canvasBytes(1), rasters: map[int]spanRaster{0: {canvas: ui.NewCanvas(n, n), bytes: spanBytes}}, visible: true}
	r.wet[ink.Cell{}] = wet
	r.account()
	if r.stats.WetBytes != canvasBytes(1)+spanBytes {
		t.Fatal("retained span dependency was not counted", r.stats)
	}
	r.evictWet()
	if wet.canvas == nil || len(wet.rasters) != 1 || r.stats.WetOverage == 0 {
		t.Fatal("visible wet resources were dropped")
	}
	wet.visible = false
	r.evictWet()
	if wet.canvas != nil || wet.rasters != nil || r.stats.WetBytes != 0 {
		t.Fatal("eviction retained an indirect dependency", r.stats)
	}
	r.dispose()
	if r.stats.DryBytes != 0 || r.stats.WetBytes != 0 {
		t.Fatal("dispose retained resources", r.stats)
	}
}

func TestDryTileMaskBytesUsesClippedBounds(t *testing.T) {
	r := newRenderer(tileTestEditor(t), Options{TileDIP: 512})
	r.density = 1
	clip := r.tileRect(ink.Cell{}, 1)
	small := ink.Rect{Min: ink.Vec{X: 10, Y: 10}, Max: ink.Vec{X: 60, Y: 30}}
	got := r.clippedMaskBytes(small, clip)
	if got != 50*20 {
		t.Fatalf("clippedMaskBytes(small)=%d, want %d", got, 50*20)
	}
	huge := ink.Rect{Min: ink.Vec{X: -1000, Y: -1000}, Max: ink.Vec{X: 2000, Y: 2000}}
	if capped := r.clippedMaskBytes(huge, clip); capped != r.maskBytes(1) {
		t.Fatalf("clippedMaskBytes(huge)=%d, want cap %d", capped, r.maskBytes(1))
	}
	outside := ink.Rect{Min: ink.Vec{X: 900, Y: 900}, Max: ink.Vec{X: 1000, Y: 1000}}
	if zero := r.clippedMaskBytes(outside, clip); zero != 0 {
		t.Fatalf("clippedMaskBytes(outside)=%d, want 0", zero)
	}
}

func TestDryTileDeltaAppendMatchesFullRebuild(t *testing.T) {
	e := tileTestEditor(t)
	pen := ink.DefaultPen()
	pen.Color = ink.Color{R: 20, G: 40, B: 80, A: 255}
	base, err := ink.NewStroke(1, 1, pen, []ink.Point{tileTestPoint(20, 40, 6), tileTestPoint(180, 40, 6)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Append(base); err != nil {
		t.Fatal(err)
	}
	var stats Stats
	now := 0.0
	r := newRenderer(e, Options{TileDIP: 256, Stats: &stats, Clock: func() float64 { now += 16; return now }})
	var boxEl ui.Element
	tt := ui.NewTester(func() {
		boxEl = ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(r.dryPaint)
	}, 256, 256)
	defer tt.Close()
	_ = tt.Image()
	tt.Advance(16 * 1e6)

	// Append a multi-segment translucent highlighter stroke on top of tile (0,0).
	hl := ink.DefaultHighlighter()
	hl.Color = ink.Color{R: 255, G: 200, B: 40, A: 110}
	s2, err := ink.NewStroke(2, 2, hl, []ink.Point{tileTestPoint(60, 20, 10), tileTestPoint(80, 40, 10), tileTestPoint(100, 60, 10)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ch, err := e.Append(s2)
	if err != nil {
		t.Fatal(err)
	}
	r.update(ink.Update{Dry: true, Change: ch})
	tile := r.dry[tileKey{ink.Cell{X: 0, Y: 0}, 1}]
	if tile == nil || !tile.deltaDirty || tile.dirty || len(tile.deltaStrokes) != 1 {
		t.Fatalf("expected single delta append on tile (0,0): %+v", tile)
	}
	boxEl.Repaint()
	tt.Frame()
	deltaImg := tt.Image()
	if tile.deltaCanvas == nil || tile.deltaBytes <= 0 {
		t.Fatalf("expected active deltaCanvas with accounted bytes: %+v", tile)
	}

	// Compare pixel-for-pixel against a fresh full rebuild renderer.
	ref := newRenderer(e, Options{TileDIP: 256})
	ttRef := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(ref.dryPaint)
	}, 256, 256)
	defer ttRef.Close()
	refImg := ttRef.Image()
	for y := range 256 {
		for x := range 256 {
			a, b := deltaImg.RGBAAt(x, y), refImg.RGBAAt(x, y)
			dr, dg, db, da := int(a.R)-int(b.R), int(a.G)-int(b.G), int(a.B)-int(b.B), int(a.A)-int(b.A)
			if dr < -1 || dr > 1 || dg < -1 || dg > 1 || db < -1 || db > 1 || da < -1 || da > 1 {
				t.Fatalf("delta pixel mismatch at (%d,%d): delta=%v ref=%v", x, y, a, b)
			}
		}
	}

	// Same PaintGroup append must fall back to full rebuild.
	s3, err := ink.NewStroke(3, 2, hl, []ink.Point{tileTestPoint(80, 20, 10), tileTestPoint(80, 70, 10)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ch3, err := e.Append(s3)
	if err != nil {
		t.Fatal(err)
	}
	r.update(ink.Update{Dry: true, Change: ch3})
	if !tile.dirty || tile.deltaCanvas != nil || len(tile.deltaStrokes) != 0 {
		t.Fatalf("same-PaintGroup append did not invalidate delta: %+v", tile)
	}
	tt.Advance(16 * 1e6)
	boxEl.Repaint()
	tt.Frame()
	if tile.deltaCanvas != nil || !tile.baseKnown {
		t.Fatalf("expected compacted base after full rebuild: %+v", tile)
	}

	// Exceeding maxDryDeltaStrokes must compact into base.
	for i := 0; i <= maxDryDeltaStrokes; i++ {
		id := ink.StrokeID(10 + i)
		s, err := ink.NewStroke(id, ink.PaintGroupID(id), pen, []ink.Point{tileTestPoint(10+float64(i)*2, 120, 2), tileTestPoint(14+float64(i)*2, 140, 2)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		ch, err := e.Append(s)
		if err != nil {
			t.Fatal(err)
		}
		r.update(ink.Update{Dry: true, Change: ch})
	}
	if !tile.dirty || tile.deltaCanvas != nil {
		t.Fatalf("expected compaction after maxDryDeltaStrokes appends: %+v", tile)
	}
	tt.Advance(16 * 1e6)
	boxEl.Repaint()
	tt.Frame()
	if tile.deltaCanvas != nil || tile.deltaBytes != 0 || !tile.baseKnown {
		t.Fatalf("expected clean compacted base after overflow: %+v", tile)
	}
}

func TestWetRegistrationOnlyCountsAppendedPoints(t *testing.T) {
	e := tileTestEditor(t)
	b := ink.DefaultPen()
	b.Smoothing = ink.SmoothingOff
	if err := e.SetBrush(b); err != nil {
		t.Fatal(err)
	}
	r := newRenderer(e, Options{})
	cancel := e.Observe(r.update)
	defer cancel()
	if err := e.Pointer(ink.PointerInput{Kind: ink.Press, Device: ink.Stylus, Sample: ink.Sample{Position: ink.Vec{X: -40, Y: 30}, Time: 0, Pressure: .5, PressureKnown: true}}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 150; i++ {
		if err := e.Pointer(ink.PointerInput{Kind: ink.Move, Device: ink.Stylus, Sample: ink.Sample{Position: ink.Vec{X: float64(i)*4 - 40, Y: 30}, Time: float64(i), Pressure: .5, PressureKnown: true}}); err != nil {
			t.Fatal(err)
		}
	}
	count := e.ActiveBuilder().PointCount()
	if r.stats.WetInputPoints != uint64(count) || len(r.spans) != 3 {
		t.Fatal("authoritative prefix was copied/recounted", r.stats.WetInputPoints, count, len(r.spans))
	}
	before := r.stats.WetInputPoints
	r.update(ink.Update{Wet: true})
	r.setDensity(2)
	if r.stats.WetInputPoints != before || len(r.spans) != 3 {
		t.Fatal("prediction or density change counted as input")
	}
	for _, span := range r.spans {
		if span.last-span.first > spanSegments {
			t.Fatal("unbounded wet span", span)
		}
	}
	e.Cancel()
	if r.builder != nil || len(r.wet) != 0 || r.stats.WetBytes != 0 {
		t.Fatal("cancel retained active raster ownership")
	}
}

func TestWorldClippingPrecedesFloat32Conversion(t *testing.T) {
	// A long centerline crossing the tile remains a short local line rather
	// than losing its endpoint differences at float32 world-coordinate scale.
	r := newRenderer(tileTestEditor(t), Options{})
	clip := tileRect(ink.Cell{X: 1000000000}, 1)
	x := clip.Min.X
	points := []ink.Point{tileTestPoint(x-1000000, 80, 5), tileTestPoint(x+1000000, 80, 5)}
	width, ok := r.constantLine(len(points), func(i int) ink.Point { return points[i] }, clip)
	if !ok || width != 10 || len(r.line) != 2 {
		t.Fatal("constant run did not clip", width, ok, r.line)
	}
	if r.line[0][0] != -5 || r.line[1][0] != float32(clip.Width()+5) {
		t.Fatal("world coordinates leaked into local line", r.line)
	}
}
