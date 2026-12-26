package myinkui

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
)

const (
	tileDIP               = 256.0
	tileGutter            = 2
	spanSegments          = 64
	maxDryDeltaStrokes    = 32
	defaultDryBytes int64 = 64 << 20
	defaultWetBytes int64 = 16 << 20
)

type tileKey struct {
	cell    ink.Cell
	density float64
}

type dryGeometry struct {
	spans    []ink.Span
	cells    map[ink.Cell][]int
	overflow []int
	density  float64
	bytes    int64
}

type dryTile struct {
	canvas       *ui.Canvas
	deltaCanvas  *ui.Canvas
	deltaStrokes []*ink.Stroke
	deltaDirty   bool
	deltaBuiltAt time.Time
	deltaBytes   int64
	baseKnown    bool
	lastGroup    ink.PaintGroupID
	dirty        bool
	generation   uint64
	builtAt      time.Time
	used         uint64
	visible      bool
	bytes        int64
}

func (t *dryTile) invalidateFull() {
	t.dirty = true
	t.generation++
	t.clearDelta()
	t.baseKnown = false
}

func (t *dryTile) clearDelta() {
	t.deltaCanvas = nil
	t.deltaStrokes = nil
	t.deltaDirty = false
	t.deltaBuiltAt = time.Time{}
	t.deltaBytes = 0
}

type wetSpan struct {
	first, last int
	bounds      ink.Rect
	overflow    bool
}

type spanRaster struct {
	canvas  *ui.Canvas
	bytes   int64
	builtAt time.Time
}

type wetTile struct {
	builtAt time.Time
	// spans is canonical, not a raster dependency. The builder owns its points.
	spans   []int
	rasters map[int]spanRaster
	canvas  *ui.Canvas
	dirty   bool
	used    uint64
	visible bool
	bytes   int64
}

type renderer struct {
	editor               *ink.Editor
	stats                *Stats
	renderMode           RenderMode
	dryTarget, wetTarget int64
	tileDIP              float64
	tileGutter           int
	spanSegments         int
	maxDensity              float64
	tessTolerance           float64
	forceWetPolyline        bool
	naiveHighlighterOverlap bool
	dry                     map[tileKey]*dryTile
	dryGeometry          map[uint64]*dryGeometry
	wet                  map[ink.Cell]*wetTile
	density              float64
	frame                uint64
	disposed             bool
	builder              *ink.StrokeBuilder
	processed            int
	spans                []wetSpan
	overflow             []int
	prediction           []ink.Point
	predictionCells      map[ink.Cell]struct{}
	predictionOverflow   bool
	geometry             ink.Geometry
	path                 ui.Path
	line                 [][2]float32
}

func newRenderer(editor *ink.Editor, options Options) *renderer {
	stats := options.Stats
	if stats == nil {
		stats = new(Stats)
	}
	dry, wet := options.DryCacheBytes, options.WetCacheBytes
	if dry <= 0 {
		dry = defaultDryBytes
	}
	if wet <= 0 {
		wet = defaultWetBytes
	}
	mode := options.RenderMode
	if mode > RenderDirectSeparated {
		mode = RenderWetDrySeparated
	}
	tdip := options.TileDIP
	if tdip <= 0 || !validNumber(tdip) {
		tdip = tileDIP
	}
	tdip = min(2048, max(32, tdip))
	gutter := options.TileGutter
	if gutter == 0 {
		gutter = tileGutter
	}
	gutter = min(16, max(0, gutter))
	spans := options.SpanSegments
	if spans <= 0 {
		spans = spanSegments
	}
	spans = min(256, max(8, spans))
	maxD := options.MaxDensity
	if maxD <= 0 || !validNumber(maxD) {
		maxD = 4
	}
	maxD = min(8, max(1, maxD))
	tol := options.TessellationTolerance
	if tol <= 0 || !validNumber(tol) {
		tol = .2
	}
	tol = min(2, max(.05, tol))
	return &renderer{editor: editor, stats: stats, renderMode: mode, dryTarget: dry, wetTarget: wet,
		tileDIP: tdip, tileGutter: gutter, spanSegments: spans, maxDensity: maxD, tessTolerance: tol,
		forceWetPolyline: options.ForceWetPolyline, naiveHighlighterOverlap: options.NaiveHighlighterOverlap,
		dry: make(map[tileKey]*dryTile), dryGeometry: make(map[uint64]*dryGeometry), wet: make(map[ink.Cell]*wetTile), density: 1,
		predictionCells: make(map[ink.Cell]struct{})}
}

// A bucket never undersamples until the 1024-pixel interior cap. One raster
// pixel is the minimum: this also keeps coordinates and gutters bounded at
// unusually small public-core viewport scales.
func (r *renderer) densityBucket(scale float64) float64 {
	return min(r.maxDensity, max(1.0/r.tileDIP, math.Exp2(math.Ceil(math.Log2(scale)))))
}
func (r *renderer) tilePixels(density float64) int {
	return int(r.tileDIP*density) + 2*r.tileGutter
}
func (r *renderer) canvasBytes(density float64) int64 {
	n := int64(r.tilePixels(density))
	return 4 * n * n
}
func (r *renderer) maskBytes(density float64) int64 {
	n := int64(r.tilePixels(density))
	return n * n
}
func (r *renderer) tileRect(cell ink.Cell, density float64) ink.Rect {
	a := ink.Vec{X: float64(cell.X) * r.tileDIP, Y: float64(cell.Y) * r.tileDIP}
	return ink.Rect{Min: a, Max: a.Add(ink.Vec{X: r.tileDIP, Y: r.tileDIP})}.Expand(float64(r.tileGutter) / density)
}
func (r *renderer) interiorRect(c ink.Cell) ink.Rect {
	a := ink.Vec{X: float64(c.X) * r.tileDIP, Y: float64(c.Y) * r.tileDIP}
	return ink.Rect{Min: a, Max: a.Add(ink.Vec{X: r.tileDIP, Y: r.tileDIP})}
}

func densityBucket(scale float64) float64 {
	return min(4, max(1.0/256, math.Exp2(math.Ceil(math.Log2(scale)))))
}

func tilePixels(density float64) int { return int(tileDIP*density) + 2*tileGutter }
func canvasBytes(density float64) int64 {
	n := int64(tilePixels(density))
	return 4 * n * n
}
func maskBytes(density float64) int64 {
	n := int64(tilePixels(density))
	return n * n
}
func tileRect(cell ink.Cell, density float64) ink.Rect {
	a := ink.Vec{X: float64(cell.X) * tileDIP, Y: float64(cell.Y) * tileDIP}
	return ink.Rect{Min: a, Max: a.Add(ink.Vec{X: tileDIP, Y: tileDIP})}.Expand(tileGutter / density)
}

// clipLine is Liang-Barsky clipping in float64 world space. It is also the
// conservative capsule/rectangle test used to filter grid-index candidates.
func clipLine(a, b ink.Vec, r ink.Rect) (ink.Vec, ink.Vec, bool) {
	d := b.Sub(a)
	lo, hi := 0.0, 1.0
	for _, edge := range [4][2]float64{{-d.X, a.X - r.Min.X}, {d.X, r.Max.X - a.X}, {-d.Y, a.Y - r.Min.Y}, {d.Y, r.Max.Y - a.Y}} {
		p, q := edge[0], edge[1]
		if p == 0 {
			if q < 0 {
				return ink.Vec{}, ink.Vec{}, false
			}
			continue
		}
		t := q / p
		if p < 0 {
			lo = max(lo, t)
		} else {
			hi = min(hi, t)
		}
		if lo > hi {
			return ink.Vec{}, ink.Vec{}, false
		}
	}
	return a.Add(d.Mul(lo)), a.Add(d.Mul(hi)), true
}
func segmentTouches(a, b ink.Point, r ink.Rect) bool {
	_, _, ok := clipLine(a.Position, b.Position, r.Expand(max(a.Radius, b.Radius)))
	return ok
}

func (r *renderer) update(u ink.Update) {
	if r.disposed {
		return
	}
	if u.Reset {
		clear(r.dry)
		clear(r.dryGeometry)
	}
	// Removed/replaced immutable revisions have no future compilation consumer.
	// Their retained tile scenes own pixels, not this disposable span index.
	for _, s := range u.Change.Before {
		delete(r.dryGeometry, s.Revision())
	}
	if u.Dry {
		tailAppend := !u.Reset && !u.Change.Preview && len(u.Change.Before) == 0 && len(u.Change.After) == 1 && u.Change.After[0] != nil && u.Change.After[0] == r.editor.Document().LastStroke()
		if tailAppend {
			s := u.Change.After[0]
			mark := func(key tileKey, t *dryTile) {
				if t.canvas != nil && t.baseKnown && !t.dirty && s.PaintGroup() != t.lastGroup && len(t.deltaStrokes) < maxDryDeltaStrokes {
					t.deltaStrokes = append(t.deltaStrokes, s)
					t.deltaDirty = true
					t.lastGroup = s.PaintGroup()
					t.generation++
					return
				}
				t.invalidateFull()
			}
			visited := map[tileKey]struct{}{}
			for i := range s.PointCount() {
				a, b := s.PointAt(max(0, i-1)), s.PointAt(i)
				aa, bb := a, b
				aa.Radius += float64(r.tileGutter) / r.density
				bb.Radius += float64(r.tileGutter) / r.density
				ok := ink.VisitSegmentCells(aa, bb, r.tileDIP, func(c ink.Cell) {
					key := tileKey{c, r.density}
					if _, dup := visited[key]; dup {
						return
					}
					if t := r.dry[key]; t != nil && segmentTouches(a, b, r.tileRect(c, r.density)) {
						visited[key] = struct{}{}
						mark(key, t)
					}
				})
				if !ok {
					for key, t := range r.dry {
						if _, dup := visited[key]; dup {
							continue
						}
						if segmentTouches(a, b, r.tileRect(key.cell, key.density)) {
							visited[key] = struct{}{}
							mark(key, t)
						}
					}
				}
			}
		} else {
			for _, list := range [][]*ink.Stroke{u.Change.Before, u.Change.After} {
				for _, s := range list {
					for i := range s.PointCount() {
						a, b := s.PointAt(max(0, i-1)), s.PointAt(i)
						aa, bb := a, b
						aa.Radius += float64(r.tileGutter) / r.density
						bb.Radius += float64(r.tileGutter) / r.density
						ok := ink.VisitSegmentCells(aa, bb, r.tileDIP, func(c ink.Cell) {
							key := tileKey{c, r.density}
							if t := r.dry[key]; t != nil && segmentTouches(a, b, r.tileRect(c, r.density)) {
								t.invalidateFull()
							}
						})
						if !ok {
							// Exceptional giant radii/coordinates do not allocate a giant grid.
							for key, t := range r.dry {
								if segmentTouches(a, b, r.tileRect(key.cell, key.density)) {
									t.invalidateFull()
								}
							}
						}
					}
				}
			}
		}
	}
	if u.Wet || u.Reset {
		r.syncWet()
	}
	// Gauges are refreshed during paint, not by scanning retained resources on
	// every input sample. A completed/cancelled gesture releases wet ownership
	// immediately, before the next frame performs the dry handoff.
	if r.builder == nil {
		r.stats.WetBytes = 0
		r.stats.WetTiles = 0
		r.stats.WetOverage = 0
	}
	if u.Reset {
		r.stats.DryBytes = 0
		r.stats.DryTiles = 0
		r.stats.DryOverage = 0
	}
}

func (r *renderer) clearWet() {
	clear(r.wet)
	clear(r.predictionCells)
	r.spans = nil
	r.overflow = nil
	r.prediction = nil
	r.predictionOverflow = false
	r.processed = 0
}

func (r *renderer) wetCell(c ink.Cell) *wetTile {
	t := r.wet[c]
	if t == nil {
		t = &wetTile{dirty: true}
		r.wet[c] = t
	}
	return t
}

func (r *renderer) registerSegment(index int, a, b ink.Point) {
	span := &r.spans[index]
	span.bounds = span.bounds.Union(ink.Rectangle(a.Position, a.Position).Expand(a.Radius)).Union(ink.Rectangle(b.Position, b.Position).Expand(b.Radius))
	// Expand only the grid visitation radius. The final test uses the actual
	// varying-radius segment and this density's padded tile rectangle.
	aa, bb := a, b
	aa.Radius += float64(r.tileGutter) / r.density
	bb.Radius += float64(r.tileGutter) / r.density
	ok := ink.VisitSegmentCells(aa, bb, r.tileDIP, func(c ink.Cell) {
		if !segmentTouches(a, b, r.tileRect(c, r.density)) {
			return
		}
		t := r.wetCell(c)
		if len(t.spans) == 0 || t.spans[len(t.spans)-1] != index {
			t.spans = append(t.spans, index)
		}
		t.dirty = true
	})
	if !ok && !span.overflow {
		span.overflow = true
		r.overflow = append(r.overflow, index)
	}
	if !ok {
		for c, t := range r.wet {
			if segmentTouches(a, b, r.tileRect(c, r.density)) {
				t.dirty = true
			}
		}
	}
}

func (r *renderer) syncWet() {
	b := r.editor.ActiveBuilder()
	if b != r.builder {
		r.clearWet()
		r.builder = b
	}
	if b == nil {
		return
	}
	n := b.PointCount()
	for i := r.processed; i < n; i++ {
		id := max(0, (i-1)/r.spanSegments)
		if id == len(r.spans) {
			r.spans = append(r.spans, wetSpan{first: id * r.spanSegments, last: i, bounds: ink.EmptyRect()})
		}
		r.spans[id].last = i
		r.registerSegment(id, b.PointAt(max(0, i-1)), b.PointAt(i))
	}
	r.stats.WetInputPoints += uint64(n - r.processed)
	r.processed = n
	r.replacePrediction()
}

func (r *renderer) replacePrediction() {
	for c := range r.predictionCells {
		if t := r.wet[c]; t != nil {
			t.dirty = true
		}
	}
	clear(r.predictionCells)
	if r.predictionOverflow {
		for _, t := range r.wet {
			t.dirty = true
		}
	}
	r.predictionOverflow = false
	r.prediction = r.prediction[:0]
	if r.processed == 0 {
		return
	}
	p := r.builder.Prediction()
	if len(p) == 0 {
		return
	}
	r.prediction = append(r.prediction, r.builder.PointAt(r.processed-1))
	r.prediction = append(r.prediction, p...)
	for i := 1; i < len(r.prediction); i++ {
		a, b := r.prediction[i-1], r.prediction[i]
		aa, bb := a, b
		aa.Radius += float64(r.tileGutter) / r.density
		bb.Radius += float64(r.tileGutter) / r.density
		if !ink.VisitSegmentCells(aa, bb, r.tileDIP, func(c ink.Cell) {
			if !segmentTouches(a, b, r.tileRect(c, r.density)) {
				return
			}
			r.predictionCells[c] = struct{}{}
			r.wetCell(c).dirty = true
		}) {
			r.predictionOverflow = true
		}
	}
	if r.predictionOverflow {
		for _, t := range r.wet {
			t.dirty = true
		}
	}
}

func (r *renderer) setDensity(density float64) {
	if r.density == density {
		return
	}
	r.density = density
	clear(r.dry)
	// Immutable span geometry survives a density change. Rebuild only the cell
	// membership (its two-pixel gutter changed) and density-dependent resources.
	clear(r.wet)
	clear(r.predictionCells)
	r.predictionOverflow = false
	if r.builder != nil {
		for id, span := range r.spans {
			for i := span.first; i <= span.last; i++ {
				first := max(span.first, i-1)
				r.registerSegment(id, r.builder.PointAt(first), r.builder.PointAt(i))
			}
		}
		r.replacePrediction()
	}
	r.account()
}

// visibleCells uses the root draw box's absolute origin, while the editor's
// viewport and pointer positions are element-local.
func (r *renderer) visibleCells(p *ui.Painter, box ui.Rect) (ink.Cell, ink.Cell, ink.Rect, bool) {
	clip := p.Visible()
	x0, y0 := max(box.X, clip.X), max(box.Y, clip.Y)
	x1, y1 := min(box.X+box.W, clip.X+clip.W), min(box.Y+box.H, clip.Y+clip.H)
	if x1 <= x0 || y1 <= y0 {
		return ink.Cell{}, ink.Cell{}, ink.Rect{}, false
	}
	v := r.editor.Viewport()
	world := ink.Rectangle(v.ScreenToWorld(ink.Vec{X: float64(x0 - box.X), Y: float64(y0 - box.Y)}), v.ScreenToWorld(ink.Vec{X: float64(x1 - box.X), Y: float64(y1 - box.Y)}))
	a, b := ink.CellAt(world.Min, r.tileDIP), ink.CellAt(world.Max, r.tileDIP)
	return ink.Cell{X: a.X - 1, Y: a.Y - 1}, ink.Cell{X: b.X + 1, Y: b.Y + 1}, world, true
}
func interiorRect(c ink.Cell) ink.Rect {
	a := ink.Vec{X: float64(c.X) * tileDIP, Y: float64(c.Y) * tileDIP}
	return ink.Rect{Min: a, Max: a.Add(ink.Vec{X: tileDIP, Y: tileDIP})}
}

func (r *renderer) newCanvas() *ui.Canvas {
	r.stats.CanvasCreations++
	n := r.tilePixels(r.density)
	return ui.NewCanvas(n, n)
}

// strokeGeometry builds a disposable spatial index over immutable 64-segment
// spans once per geometry revision. Paint queries never scan the full stroke.
func (r *renderer) strokeGeometry(s *ink.Stroke) *dryGeometry {
	g := r.dryGeometry[s.Revision()]
	if g != nil && g.density == r.density {
		return g
	}
	if g == nil {
		g = &dryGeometry{}
		for span := range s.SpansWith(r.spanSegments) {
			g.spans = append(g.spans, span)
		}
		r.dryGeometry[s.Revision()] = g
	}
	g.cells = make(map[ink.Cell][]int)
	g.overflow = g.overflow[:0]
	g.density = r.density
	for id, span := range g.spans {
		overflow := false
		for i := span.First; i <= span.Last; i++ {
			a, b := s.PointAt(max(span.First, i-1)), s.PointAt(i)
			aa, bb := a, b
			aa.Radius += float64(r.tileGutter) / r.density
			bb.Radius += float64(r.tileGutter) / r.density
			if !ink.VisitSegmentCells(aa, bb, r.tileDIP, func(c ink.Cell) {
				if !segmentTouches(a, b, r.tileRect(c, r.density)) {
					return
				}
				ids := g.cells[c]
				if len(ids) == 0 || ids[len(ids)-1] != id {
					g.cells[c] = append(ids, id)
				}
			}) {
				overflow = true
			}
		}
		if overflow {
			g.overflow = append(g.overflow, id)
		}
	}
	g.bytes = int64(cap(g.spans))*48 + int64(cap(g.overflow))*8
	for _, ids := range g.cells {
		g.bytes += 64 + int64(cap(ids))*8
	}
	return g
}

func (r *renderer) appendDryStroke(s *ink.Stroke, c ink.Cell, clip ink.Rect) bool {
	g := r.strokeGeometry(s)
	nonempty := false
	compile := func(id int) {
		span := g.spans[id]
		if !span.Bounds.Intersects(clip) {
			return
		}
		count := span.Last - span.First + 1
		at := func(i int) ink.Point { return s.PointAt(span.First + i) }
		r.stats.DryGeometryPoints += uint64(count)
		capS := s.Brush().CapStyle
		if len(g.spans) > 1 {
			// Use RoundCap on interior span cuts so FlatCap never leaves 64-segment seams.
			capS = ink.RoundCap
		}
		nonempty = r.appendGeometry(count, at, clip, capS) || nonempty
	}
	ids := g.cells[c]
	for _, id := range ids {
		compile(id)
	}
	for _, id := range g.overflow {
		present := false
		for _, candidate := range ids {
			if candidate == id {
				present = true
				break
			}
		}
		if !present {
			compile(id)
		}
	}
	return nonempty
}

func (r *renderer) account() {
	var dry, wet int64
	nd, nw := 0, 0
	for _, g := range r.dryGeometry {
		dry += g.bytes
	}
	for _, t := range r.dry {
		dry += t.bytes + t.deltaBytes
		if t.canvas != nil || t.deltaCanvas != nil {
			nd++
		}
	}
	for _, t := range r.wet {
		// Include canonical per-cell lists as well as every retained span raster.
		wet += t.bytes + int64(cap(t.spans))*8
		for _, s := range t.rasters {
			wet += s.bytes
		}
		if t.canvas != nil {
			nw++
		}
	}
	wet += int64(cap(r.spans))*64 + int64(cap(r.overflow))*8 + int64(cap(r.prediction))*88
	r.stats.DryBytes, r.stats.WetBytes = dry, wet
	r.stats.DryTiles, r.stats.WetTiles = nd, nw
	r.stats.DryOverage = max(0, dry-r.dryTarget)
	r.stats.WetOverage = max(0, wet-r.wetTarget)
}

func (r *renderer) evictDry() {
	r.account()
	for r.stats.DryBytes > r.dryTarget {
		var key tileKey
		var victim *dryTile
		for k, t := range r.dry {
			if !t.visible && (victim == nil || t.used < victim.used) {
				key, victim = k, t
			}
		}
		if victim == nil {
			break
		}
		delete(r.dry, key)
		r.account()
	}
	// Span metadata is independently reconstructible and is not referenced by
	// retained canvas scenes. Under pressure discard whole derived indices.
	if r.stats.DryBytes > r.dryTarget {
		clear(r.dryGeometry)
		r.account()
	}
	// Keep empty entries in this frame's prefetch band: translating inside the
	// same world tiles must not repeat their document queries on every frame.
	for k, t := range r.dry {
		if t.used != r.frame && t.canvas == nil {
			delete(r.dry, k)
		}
	}
}
func (r *renderer) evictWet() {
	r.account()
	for r.stats.WetBytes > r.wetTarget {
		var victim *wetTile
		for _, t := range r.wet {
			if !t.visible && (t.canvas != nil || len(t.rasters) > 0) && (victim == nil || t.used < victim.used) {
				victim = t
			}
		}
		if victim == nil {
			break
		}
		// The final scene references its spans. Release the entire dependency set,
		// never just the cache's wrapper around a still-retained span bitmap.
		victim.canvas = nil
		victim.rasters = nil
		victim.bytes = 0
		victim.dirty = true
		r.account()
	}
}

func (r *renderer) dispose() {
	if r.disposed {
		return
	}
	r.disposed = true
	clear(r.dry)
	clear(r.dryGeometry)
	r.clearWet()
	r.builder = nil
	r.spans = nil
	r.overflow = nil
	r.prediction = nil
	r.path = ui.Path{}
	r.line = nil
	r.account()
}
