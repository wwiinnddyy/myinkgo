package myinkui

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
)

func brushColor(b ink.Brush, opaque bool) style.Color {
	a := float32(b.Color.A) / 255
	if opaque {
		a = 1
	}
	return style.RGBA(b.Color.R, b.Color.G, b.Color.B, a)
}

// appendGeometry consumes borrowed float64 contours immediately. All conversion
// to float32 happens after world clipping and subtraction of the tile origin.
func (r *renderer) appendGeometry(count int, at func(int) ink.Point, clip ink.Rect, capStyle ink.CapStyle) bool {
	nonempty := false
	r.geometry.RangeWithCap(count, at, clip, r.tessTolerance/r.density, capStyle, func(vertices []ink.Vec) {
		if len(vertices) < 3 {
			return
		}
		nonempty = true
		for i, v := range vertices {
			x, y := float32((v.X-clip.Min.X)*r.density), float32((v.Y-clip.Min.Y)*r.density)
			if i == 0 {
				r.path.MoveTo(x, y)
			} else {
				r.path.LineTo(x, y)
			}
		}
		r.path.Close()
	})
	return nonempty
}

func (r *renderer) drawDirectStroke(p *ui.Painter, box ui.Rect, count int, at func(int) ink.Point, brush ink.Brush, view ink.Viewport, clip ink.Rect) {
	if count == 0 {
		return
	}
	if r.forceWetPolyline && count >= 2 {
		r.line = r.line[:0]
		sum := 0.0
		for i := range count {
			pt := at(i)
			sum += pt.Radius
			q := view.WorldToScreen(pt.Position)
			r.line = append(r.line, [2]float32{box.X + float32(q.X), box.Y + float32(q.Y)})
		}
		w := float32(2 * (sum / float64(count)) * view.Scale)
		p.StrokePolyline(r.line, max(1, w), brushColor(brush, false))
		return
	}
	r.path.Reset()
	nonempty := false
	r.geometry.RangeWithCap(count, at, clip, r.tessTolerance/max(.25, view.Scale), brush.CapStyle, func(vertices []ink.Vec) {
		if len(vertices) < 3 {
			return
		}
		nonempty = true
		for i, v := range vertices {
			q := view.WorldToScreen(v)
			x, y := box.X+float32(q.X), box.Y+float32(q.Y)
			if i == 0 {
				r.path.MoveTo(x, y)
			} else {
				r.path.LineTo(x, y)
			}
		}
		r.path.Close()
	})
	if nonempty {
		p.FillPath(&r.path, brushColor(brush, false))
	}
}

func (r *renderer) directDryPaint(p *ui.Painter, box ui.Rect) {
	if r.disposed {
		return
	}
	r.stats.DirectRedraws++
	view := r.editor.Viewport()
	clip := ink.Rectangle(view.ScreenToWorld(ink.Vec{}), view.ScreenToWorld(ink.Vec{X: float64(box.W), Y: float64(box.H)}))
	strokes := r.editor.ViewQuery(clip)
	p.Clip(box, 0, func() {
		for _, s := range strokes {
			r.stats.DirectStrokesPainted++
			r.drawDirectStroke(p, box, s.PointCount(), s.PointAt, s.Brush(), view, clip)
		}
	})
}

func (r *renderer) directWetPaint(p *ui.Painter, box ui.Rect) {
	if r.disposed {
		return
	}
	view := r.editor.Viewport()
	clip := ink.Rectangle(view.ScreenToWorld(ink.Vec{}), view.ScreenToWorld(ink.Vec{X: float64(box.W), Y: float64(box.H)}))
	p.Clip(box, 0, func() {
		if b := r.editor.ActiveBuilder(); b != nil && b.PointCount() > 0 {
			bn := b.PointCount()
			pred := b.Prediction()
			total := bn + len(pred)
			at := func(i int) ink.Point {
				if i < bn {
					return b.PointAt(i)
				}
				return pred[i-bn]
			}
			r.drawDirectStroke(p, box, total, at, r.editor.ActiveBrush(), view, clip)
		}
	})
}

// directPaint is the untiled, unseparated baseline (NO #3770 wet/dry split,
// NO tile ui.Canvases, NO sealed spans): every repaint draws every visible
// dry stroke and the active wet stroke straight onto the Painter.
func (r *renderer) directPaint(p *ui.Painter, box ui.Rect) {
	r.directDryPaint(p, box)
	r.directWetPaint(p, box)
}

func (r *renderer) drawDry(p *ui.Painter, key tileKey, t *dryTile) {
	clip := r.tileRect(key.cell, key.density)
	strokes := r.editor.ViewQuery(clip)
	t.clearDelta()
	if len(strokes) == 0 {
		t.canvas = nil
		t.bytes = 0
		t.dirty = false
		t.baseKnown = false
		t.lastGroup = 0
		r.stats.DryTileBuilds++
		return
	}
	if t.canvas == nil {
		t.canvas = r.newCanvas()
	}
	var maskBytesTotal int64
	t.canvas.Draw(p, func(cp *ui.Painter) {
		maskBytesTotal = r.paintDryStrokeList(cp, key.cell, clip, strokes)
	})
	t.bytes = r.canvasBytes(r.density) + maskBytesTotal
	t.lastGroup = strokes[len(strokes)-1].PaintGroup()
	t.baseKnown = true
	t.dirty = false
	t.builtAt = p.Now()
	r.stats.DryTileBuilds++
}

func (r *renderer) drawDryDelta(p *ui.Painter, key tileKey, t *dryTile) {
	if len(t.deltaStrokes) == 0 {
		t.clearDelta()
		return
	}
	clip := r.tileRect(key.cell, key.density)
	if t.deltaCanvas == nil {
		t.deltaCanvas = r.newCanvas()
	}
	var maskBytesTotal int64
	t.deltaCanvas.Draw(p, func(cp *ui.Painter) {
		maskBytesTotal = r.paintDryStrokeList(cp, key.cell, clip, t.deltaStrokes)
	})
	t.deltaBytes = r.canvasBytes(r.density) + maskBytesTotal
	t.deltaDirty = false
	t.deltaBuiltAt = p.Now()
	r.stats.DryTileBuilds++
}

func (r *renderer) paintDryStrokeList(cp *ui.Painter, cell ink.Cell, clip ink.Rect, strokes []*ink.Stroke) int64 {
	var maskBytesTotal int64
	for i := 0; i < len(strokes); {
		group := strokes[i].PaintGroup()
		brush := strokes[i].Brush()
		r.path.Reset()
		nonempty := false
		var groupBounds ink.Rect
		hasBounds := false
		for i < len(strokes) && strokes[i].PaintGroup() == group {
			s := strokes[i]
			if r.appendDryStroke(s, cell, clip) {
				nonempty = true
				sb := s.Bounds()
				if !hasBounds {
					groupBounds = sb
					hasBounds = true
				} else {
					groupBounds = groupBounds.Union(sb)
				}
			}
			i++
		}
		// Every contour of every fragment in this paint group is one nonzero
		// union fill. Its straight RGBA opacity is applied exactly once.
		if nonempty {
			cp.FillPath(&r.path, brushColor(brush, false))
			maskBytesTotal += r.clippedMaskBytes(groupBounds, clip)
		}
	}
	return maskBytesTotal
}

func (r *renderer) clippedMaskBytes(bounds, clip ink.Rect) int64 {
	x0 := max(bounds.Min.X, clip.Min.X)
	y0 := max(bounds.Min.Y, clip.Min.Y)
	x1 := min(bounds.Max.X, clip.Max.X)
	y1 := min(bounds.Max.Y, clip.Max.Y)
	if x1 <= x0 || y1 <= y0 {
		return 0
	}
	w := int64(math.Ceil((x1 - x0) * r.density))
	h := int64(math.Ceil((y1 - y0) * r.density))
	if w <= 0 || h <= 0 {
		return 0
	}
	return min(r.maskBytes(r.density), w*h)
}

// paintTile shows only the interior. Shared world boundaries are rounded once
// to the device grid; adjoining cells therefore share precisely the same edge
// even with negative world coordinates and fractional viewport translation.
func (r *renderer) paintTile(p *ui.Painter, box ui.Rect, c ink.Cell, canvas *ui.Canvas, alpha uint8) {
	if canvas == nil {
		return
	}
	view := r.editor.Viewport()
	scale := float64(p.Scale())
	x := func(cell int64) float32 {
		return float32(math.Round((float64(box.X)+view.Translation.X+float64(cell)*r.tileDIP*view.Scale)*scale) / scale)
	}
	y := func(cell int64) float32 {
		return float32(math.Round((float64(box.Y)+view.Translation.Y+float64(cell)*r.tileDIP*view.Scale)*scale) / scale)
	}
	x0, y0, x1, y1 := x(c.X), y(c.Y), x(c.X+1), y(c.Y+1)
	interior := float32(r.tileDIP * r.density)
	g := float32(r.tileGutter)
	p.ImageRegion(canvas.Bitmap(), ui.Rect{X: g, Y: g, W: interior, H: interior}, ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, ui.ImageOptions{Tint: style.RGBA(255, 255, 255, float32(alpha)/255)})
}

func (r *renderer) dryPaint(p *ui.Painter, box ui.Rect) {
	if r.disposed {
		return
	}
	r.setDensity(r.densityBucket(float64(p.Scale()) * r.editor.Viewport().Scale))
	r.frame++
	for _, t := range r.dry {
		t.visible = false
	}
	a, b, world, ok := r.visibleCells(p, box)
	if !ok {
		r.evictDry()
		return
	}
	p.Clip(box, 0, func() {
		for y := a.Y; y <= b.Y; y++ {
			for x := a.X; x <= b.X; x++ {
				c := ink.Cell{X: x, Y: y}
				key := tileKey{c, r.density}
				t := r.dry[key]
				if t == nil {
					t = &dryTile{dirty: true, generation: 1}
					r.dry[key] = t
				}
				t.visible = r.interiorRect(c).Intersects(world)
				t.used = r.frame
				// MyGo may repaint a frame after its path atlas makes room. Scenes
				// built during that attempt must be reconstructed on the same epoch;
				// scenes accepted in previous frames remain retained and untouched.
				if t.dirty || t.canvas != nil && t.builtAt.Equal(p.Now()) {
					r.drawDry(p, key, t)
				} else if t.deltaDirty || t.deltaCanvas != nil && t.deltaBuiltAt.Equal(p.Now()) {
					r.drawDryDelta(p, key, t)
				}
				if t.visible {
					r.paintTile(p, box, c, t.canvas, 255)
					if t.deltaCanvas != nil {
						r.paintTile(p, box, c, t.deltaCanvas, 255)
					}
				}
			}
		}
	})
	r.evictDry()
}

// wetSpanIDs visits the canonical cell list and exceptional overflow records.
// The latter are rare giant capsules, not an allocated document-sized grid.
func (r *renderer) wetSpanIDs(c ink.Cell, t *wetTile, visit func(int)) {
	for _, id := range t.spans {
		visit(id)
	}
	for _, id := range r.overflow {
		if !r.spans[id].bounds.Intersects(r.tileRect(c, r.density)) {
			continue
		}
		present := false
		for _, existing := range t.spans {
			if existing == id {
				present = true
				break
			}
		}
		if !present {
			visit(id)
		}
	}
}

// constantLine builds bounded, clipped runs. A NaN separator is the public
// StrokePolyline contract for disjoint runs. Wide/degenerate discs and varying
// radii go through the same canonical Geometry implementation as dry ink.
func (r *renderer) constantLine(count int, at func(int) ink.Point, clip ink.Rect) (float32, bool) {
	r.line = r.line[:0]
	if count < 2 {
		return 0, false
	}
	radius := at(0).Radius
	if radius <= 0 || radius > r.tileDIP/2 {
		return 0, false
	}
	for i := 1; i < count; i++ {
		if at(i).Radius != radius {
			return 0, false
		}
	}
	anyLength := false
	connected := false
	for i := 1; i < count; i++ {
		a, b := at(i-1).Position, at(i).Position
		if a != b {
			anyLength = true
		}
		aa, bb, ok := clipLine(a, b, clip.Expand(radius))
		if !ok {
			connected = false
			continue
		}
		av := [2]float32{float32((aa.X - clip.Min.X) * r.density), float32((aa.Y - clip.Min.Y) * r.density)}
		bv := [2]float32{float32((bb.X - clip.Min.X) * r.density), float32((bb.Y - clip.Min.Y) * r.density)}
		if !connected || len(r.line) == 0 || r.line[len(r.line)-1] != av {
			if len(r.line) > 0 {
				r.line = append(r.line, [2]float32{float32(math.NaN()), float32(math.NaN())})
			}
			r.line = append(r.line, av)
		}
		r.line = append(r.line, bv)
		connected = true
	}
	return float32(2 * radius * r.density), anyLength
}

func (r *renderer) drawWetRange(cp *ui.Painter, count int, at func(int) ink.Point, clip ink.Rect, brush ink.Brush, capStyle ink.CapStyle) bool {
	opaque := !r.naiveHighlighterOverlap
	if r.forceWetPolyline && count >= 2 {
		r.line = r.line[:0]
		sum := 0.0
		for i := range count {
			pt := at(i)
			sum += pt.Radius
			r.line = append(r.line, [2]float32{float32((pt.Position.X - clip.Min.X) * r.density), float32((pt.Position.Y - clip.Min.Y) * r.density)})
		}
		w := float32(2 * (sum / float64(count)) * r.density)
		cp.StrokePolyline(r.line, max(1, w), brushColor(brush, opaque))
		return true
	}
	if width, constant := r.constantLine(count, at, clip); constant {
		if len(r.line) == 0 {
			return false
		}
		cp.StrokePolyline(r.line, width, brushColor(brush, opaque))
		return true
	}
	r.path.Reset()
	if !r.appendGeometry(count, at, clip, capStyle) {
		return false
	}
	cp.FillPath(&r.path, brushColor(brush, opaque))
	return true
}

func (r *renderer) sealedRaster(p *ui.Painter, c ink.Cell, t *wetTile, id int) spanRaster {
	image, cached := t.rasters[id]
	if cached && !image.builtAt.Equal(p.Now()) {
		return image
	}
	if t.rasters == nil {
		t.rasters = make(map[int]spanRaster)
	}
	span := r.spans[id]
	at := func(i int) ink.Point { return r.builder.PointAt(span.first + i) }
	cv := image.canvas
	if cv == nil {
		cv = r.newCanvas()
	}
	painted := false
	cv.Draw(p, func(cp *ui.Painter) {
		// Use RoundCap on interior sealed span boundaries so FlatCap never cuts seams.
		painted = r.drawWetRange(cp, span.last-span.first+1, at, r.tileRect(c, r.density), r.editor.ActiveBrush(), ink.RoundCap)
	})
	bytes := r.canvasBytes(r.density)
	if painted {
		bytes += r.maskBytes(r.density)
	}
	image = spanRaster{canvas: cv, bytes: bytes, builtAt: p.Now()}
	t.rasters[id] = image
	r.stats.WetSpanBuilds++
	return image
}

func (r *renderer) predictionTouches(c ink.Cell) bool {
	if _, ok := r.predictionCells[c]; ok {
		return true
	}
	if !r.predictionOverflow {
		return false
	}
	clip := r.tileRect(c, r.density)
	for i := 1; i < len(r.prediction); i++ {
		if segmentTouches(r.prediction[i-1], r.prediction[i], clip) {
			return true
		}
	}
	return false
}

func (r *renderer) drawWet(p *ui.Painter, c ink.Cell, t *wetTile) {
	hasInk := false
	// Build sealed resources before the final canvas, so their retained scenes
	// never depend on that mutable canvas or any previous provisional tail.
	r.wetSpanIDs(c, t, func(id int) {
		hasInk = true
		s := r.spans[id]
		if s.last-s.first == r.spanSegments {
			r.sealedRaster(p, c, t, id)
		}
	})
	prediction := r.predictionTouches(c)
	if !hasInk && !prediction {
		t.canvas = nil
		t.rasters = nil
		t.bytes = 0
		t.dirty = false
		r.stats.WetTileBuilds++
		return
	}
	if t.canvas == nil {
		t.canvas = r.newCanvas()
	}
	masks := int64(0)
	n := float32(r.tilePixels(r.density))
	full := ui.Rect{W: n, H: n}
	clip := r.tileRect(c, r.density)
	brush := r.editor.ActiveBrush()
	t.canvas.Draw(p, func(cp *ui.Painter) {
		r.wetSpanIDs(c, t, func(id int) {
			s := r.spans[id]
			if s.last-s.first == r.spanSegments {
				image := t.rasters[id]
				cp.ImageRegion(image.canvas.Bitmap(), full, full)
			} else {
				at := func(i int) ink.Point { return r.builder.PointAt(s.first + i) }
				capS := ink.RoundCap
				if s.first == 0 && len(r.prediction) == 0 {
					capS = brush.CapStyle
				}
				if r.drawWetRange(cp, s.last-s.first+1, at, clip, brush, capS) {
					masks++
				}
			}
		})
		if prediction && r.drawWetRange(cp, len(r.prediction), func(i int) ink.Point { return r.prediction[i] }, clip, brush, ink.RoundCap) {
			masks++
		}
	})
	t.bytes = r.canvasBytes(r.density) + masks*r.maskBytes(r.density)
	t.dirty = false
	t.builtAt = p.Now()
	r.stats.WetTileBuilds++
}

func (r *renderer) wetPaint(p *ui.Painter, box ui.Rect) {
	if r.disposed {
		return
	}
	r.setDensity(r.densityBucket(float64(p.Scale()) * r.editor.Viewport().Scale))
	// Construction may occur after a gesture has already started. Normal input
	// invokes update; this initial synchronization performs no canvas drawing.
	if r.builder != r.editor.ActiveBuilder() {
		r.syncWet()
	}
	r.frame++
	for _, t := range r.wet {
		t.visible = false
	}
	if r.builder == nil {
		r.account()
		return
	}
	a, b, world, ok := r.visibleCells(p, box)
	if !ok {
		r.evictWet()
		return
	}
	p.Clip(box, 0, func() {
		for y := a.Y; y <= b.Y; y++ {
			for x := a.X; x <= b.X; x++ {
				c := ink.Cell{X: x, Y: y}
				t := r.wet[c]
				if t == nil {
					possible := r.predictionTouches(c)
					for _, id := range r.overflow {
						possible = possible || r.spans[id].bounds.Intersects(r.tileRect(c, r.density))
					}
					if !possible {
						continue
					}
					t = r.wetCell(c)
				}
				t.visible = r.interiorRect(c).Intersects(world)
				t.used = r.frame
				if t.dirty || t.canvas != nil && t.builtAt.Equal(p.Now()) {
					r.drawWet(p, c, t)
				}
				if t.visible {
					alpha := r.editor.ActiveBrush().Color.A
					if r.naiveHighlighterOverlap {
						alpha = 255
					}
					r.paintTile(p, box, c, t.canvas, alpha)
				}
			}
		}
	})
	r.evictWet()
}

func (r *renderer) overlayPaint(p *ui.Painter, box ui.Rect) {
	if r.disposed {
		return
	}
	view := r.editor.Viewport()
	color := style.RGBA(38, 111, 225, 1)
	screen := func(v ink.Vec) [2]float32 {
		q := view.WorldToScreen(v)
		return [2]float32{box.X + float32(q.X), box.Y + float32(q.Y)}
	}
	rectangle := func(bounds ink.Rect) {
		a, b := screen(bounds.Min), screen(bounds.Max)
		p.Border(ui.Rect{X: a[0], Y: a[1], W: b[0] - a[0], H: b[1] - a[1]}, color, 1, 0)
	}
	p.Clip(box, 0, func() {
		if handles, ok := r.editor.SelectionHandles(); ok {
			rectangle(r.editor.SelectionBounds())
			center := r.editor.SelectionBounds().Center()
			q := screen(center)
			p.Border(ui.Rect{X: q[0] - 4, Y: q[1] - 4, W: 8, H: 8}, color, 1, 4)
			for i, h := range handles {
				x, y := box.X+float32(h.X), box.Y+float32(h.Y)
				radius := float32(1)
				if i == 4 {
					radius = 4
				}
				p.Fill(ui.Rect{X: x - 4, Y: y - 4, W: 8, H: 8}, style.RGBA(255, 255, 255, 1), radius)
				p.Border(ui.Rect{X: x - 4, Y: y - 4, W: 8, H: 8}, color, 1, radius)
			}
			top := handles[4]
			x := box.X + float32(top.X)
			p.Line(x, box.Y+float32(top.Y)+4, x, box.Y+float32(handles[0].Y), 1, color)
		}
		if bounds, ok := r.editor.Marquee(); ok {
			rectangle(bounds)
		}
		r.line = r.line[:0]
		for v := range r.editor.LassoPoints() {
			r.line = append(r.line, screen(v))
		}
		if len(r.line) > 1 {
			r.line = append(r.line, r.line[0])
			p.StrokePolyline(r.line, 1, color)
		}
		tool := r.editor.Tool()
		if cursor, ok := r.editor.Cursor(); ok && (tool == ink.WholeEraserTool || tool == ink.PartialEraserTool) {
			radius := float32(r.editor.ActiveEraserRadius())
			p.Border(ui.Rect{X: box.X + float32(cursor.X) - radius, Y: box.Y + float32(cursor.Y) - radius, W: 2 * radius, H: 2 * radius}, style.RGBA(80, 88, 103, 1), 1, radius)
		}
	})
}
