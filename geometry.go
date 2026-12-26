package myinkgo

import (
	"iter"
	"math"
	"slices"
)

// Span is a bounded immutable range of segments; Last is an inclusive point.
type Span struct {
	First, Last int
	Bounds      Rect
}

func (s *Stroke) Spans() iter.Seq[Span] {
	return s.SpansWith(64)
}

// SpansWith partitions a stroke into bounded segment ranges of at most
// maxSegments segments each (values <= 0 select the default 64).
func (s *Stroke) SpansWith(maxSegments int) iter.Seq[Span] {
	if maxSegments <= 0 {
		maxSegments = 64
	}
	return func(yield func(Span) bool) {
		for first := 0; first < len(s.points); {
			last := min(first+maxSegments, len(s.points)-1)
			r := EmptyRect()
			for _, p := range s.points[first : last+1] {
				r = r.Union(Rectangle(p.Position, p.Position).Expand(p.Radius))
			}
			if !yield(Span{first, last, r}) || last == len(s.points)-1 {
				return
			}
			first = last
		}
	}
}

// Geometry reuses compilation scratch. Contours emits consistently wound,
// convex parts whose nonzero union is the authoritative disc/capsule union.
// The callback must consume its borrowed slice before returning.
type Geometry struct {
	vertices, work, hull []Vec
	angles               []float64
}

func (g *Geometry) Contours(points []Point, clip Rect, tolerance float64, emit func([]Vec)) {
	g.Range(len(points), func(i int) Point { return points[i] }, clip, tolerance, emit)
}

// Range compiles points obtained through read-only indexed access, avoiding
// copies of immutable strokes or a builder's authoritative prefix.
func (g *Geometry) Range(count int, at func(int) Point, clip Rect, tolerance float64, emit func([]Vec)) {
	g.RangeWithCap(count, at, clip, tolerance, RoundCap, emit)
}

// RangeWithCap compiles contours using the specified endpoint cap style.
// FlatCap omits end discs on multi-point strokes while keeping smooth interior joins.
func (g *Geometry) RangeWithCap(count int, at func(int) Point, clip Rect, tolerance float64, capStyle CapStyle, emit func([]Vec)) {
	if count == 0 || !clip.Valid() || !finite(tolerance) || tolerance <= 0 {
		return
	}
	for i := 0; i < count; i++ {
		p := at(i)
		drawDisc := capStyle != FlatCap || count == 1 || (i > 0 && i < count-1)
		// Skip redundant full interior discs only on nearly collinear, nearly constant-radius
		// spans; when radius changes (e.g. TaperStart/TaperEnd or pressure swells), adjoining
		// tangent quads have different tangent angles and require the interior disc to avoid cracks.
		if drawDisc && i > 0 && i < count-1 && p.Radius > 0 {
			prev, next := at(i-1), at(i+1)
			d0 := p.Position.Sub(prev.Position)
			d1 := next.Position.Sub(p.Position)
			l0, l1 := d0.Length(), d1.Length()
			if l0 > 0 && l1 > 0 && math.Abs(p.Radius-prev.Radius) < 0.05 && math.Abs(next.Radius-p.Radius) < 0.05 {
				cosTurn := d0.Dot(d1) / (l0 * l1)
				if cosTurn > 0.996 {
					drawDisc = false
				}
			}
		}
		if drawDisc && Rectangle(p.Position, p.Position).Expand(p.Radius).Intersects(clip) && p.Radius > 0 {
			g.disc(p.Position, p.Radius, clip, tolerance, emit)
		}
		if i == 0 {
			continue
		}
		a := at(i - 1)
		d := p.Position.Sub(a.Position)
		length := d.Length()
		if length == 0 || math.Abs(p.Radius-a.Radius) >= length {
			continue
		}
		dr := (a.Radius - p.Radius) / length
		v := d.Mul(1 / length)
		h := math.Sqrt(max(0, 1-dr*dr))
		n := Vec{-v.Y, v.X}
		left := v.Mul(dr).Add(n.Mul(h))
		right := v.Mul(dr).Sub(n.Mul(h))
		g.vertices = g.vertices[:0]
		g.vertices = append(g.vertices, a.Position.Add(left.Mul(a.Radius)), a.Position.Add(right.Mul(a.Radius)), p.Position.Add(right.Mul(p.Radius)), p.Position.Add(left.Mul(p.Radius)))
		g.clip(clip)
		if len(g.vertices) >= 3 {
			emit(g.vertices)
		}
	}
}
func (g *Geometry) disc(c Vec, r float64, clip Rect, tol float64, emit func([]Vec)) {
	const tau = 2 * math.Pi
	step := 2 * math.Acos(clamp(1-tol/r, -1, 1))
	if step < 1e-8 {
		step = math.Sqrt(8 * tol / r)
	}
	step = clamp(step, 1e-12, math.Pi/2)
	// Fast path: discs wholly inside clip are already convex and CCW-ordered,
	// avoiding clip-intersection trig, sorting, and convex-hull reconstruction.
	if c.X-r >= clip.Min.X && c.X+r <= clip.Max.X && c.Y-r >= clip.Min.Y && c.Y+r <= clip.Max.Y {
		n := max(3, int(math.Ceil(tau/step)))
		dtheta := tau / float64(n)
		ds, dc := math.Sincos(dtheta)
		g.vertices = g.vertices[:0]
		if cap(g.vertices) < n {
			g.vertices = make([]Vec, 0, n)
		}
		sy, cx := 0.0, 1.0
		for k := 0; k < n; k++ {
			if k > 0 && k&63 == 0 {
				sy, cx = math.Sincos(float64(k) * dtheta)
			} else if k > 0 {
				cx, sy = cx*dc-sy*ds, sy*dc+cx*ds
			}
			g.vertices = append(g.vertices, Vec{X: c.X + cx*r, Y: c.Y + sy*r})
		}
		emit(g.vertices)
		return
	}
	// Split only at clip intersections. Subdivide visible arcs, not an enormous
	// offscreen circle; the resulting convex hull includes enclosed clip corners.
	g.angles = append(g.angles[:0], 0, tau)
	for _, x := range [2]float64{clip.Min.X, clip.Max.X} {
		q := (x - c.X) / r
		if q >= -1 && q <= 1 {
			a := math.Acos(q)
			g.angles = append(g.angles, a, tau-a)
		}
	}
	for _, y := range [2]float64{clip.Min.Y, clip.Max.Y} {
		q := (y - c.Y) / r
		if q >= -1 && q <= 1 {
			a := math.Asin(q)
			if a < 0 {
				a += tau
			}
			b := math.Mod(math.Pi-a+tau, tau)
			g.angles = append(g.angles, a, b)
		}
	}
	slices.Sort(g.angles)
	g.vertices = g.vertices[:0]
	at := func(a float64) Vec {
		sy, cx := math.Sincos(a)
		return Vec{X: c.X + cx*r, Y: c.Y + sy*r}
	}
	for i := 1; i < len(g.angles); i++ {
		a, b := g.angles[i-1], g.angles[i]
		if b-a < 1e-14 || !clip.Expand(tol*1e-6).Contains(at((a+b)/2)) {
			continue
		}
		n := max(1, int(math.Ceil((b-a)/step)))
		dtheta := (b - a) / float64(n)
		ds, dc := math.Sincos(dtheta)
		sy, cx := math.Sincos(a)
		for k := 0; k <= n; k++ {
			if k > 0 && k&63 == 0 {
				sy, cx = math.Sincos(lerp(a, b, float64(k)/float64(n)))
			} else if k > 0 {
				cx, sy = cx*dc-sy*ds, sy*dc+cx*ds
			}
			g.vertices = append(g.vertices, Vec{X: c.X + cx*r, Y: c.Y + sy*r})
		}
	}
	for _, v := range [4]Vec{clip.Min, {clip.Max.X, clip.Min.Y}, clip.Max, {clip.Min.X, clip.Max.Y}} {
		if v.Sub(c).Length() <= r {
			g.vertices = append(g.vertices, v)
		}
	}
	if len(g.vertices) < 3 {
		return
	}
	slices.SortFunc(g.vertices, func(a, b Vec) int {
		if a.X < b.X || a.X == b.X && a.Y < b.Y {
			return -1
		}
		if a == b {
			return 0
		}
		return 1
	})
	cross := func(a, b, c Vec) float64 { d, e := b.Sub(a), c.Sub(a); return d.X*e.Y - d.Y*e.X }
	g.hull = g.hull[:0]
	for _, v := range g.vertices {
		for len(g.hull) >= 2 && cross(g.hull[len(g.hull)-2], g.hull[len(g.hull)-1], v) <= 0 {
			g.hull = g.hull[:len(g.hull)-1]
		}
		g.hull = append(g.hull, v)
	}
	lower := len(g.hull)
	for i := len(g.vertices) - 2; i >= 0; i-- {
		v := g.vertices[i]
		for len(g.hull) > lower && cross(g.hull[len(g.hull)-2], g.hull[len(g.hull)-1], v) <= 0 {
			g.hull = g.hull[:len(g.hull)-1]
		}
		g.hull = append(g.hull, v)
	}
	if len(g.hull) > 3 {
		emit(g.hull[:len(g.hull)-1])
	}
}
func (g *Geometry) clip(r Rect) {
	for side := 0; side < 4; side++ {
		if len(g.vertices) == 0 {
			return
		}
		g.work = g.work[:0]
		dist := func(v Vec) float64 {
			switch side {
			case 0:
				return v.X - r.Min.X
			case 1:
				return r.Max.X - v.X
			case 2:
				return v.Y - r.Min.Y
			default:
				return r.Max.Y - v.Y
			}
		}
		prev := g.vertices[len(g.vertices)-1]
		dp := dist(prev)
		for _, v := range g.vertices {
			dv := dist(v)
			if (dp >= 0) != (dv >= 0) {
				g.work = append(g.work, mix(prev, v, dp/(dp-dv)))
			}
			if dv >= 0 {
				g.work = append(g.work, v)
			}
			prev = v
			dp = dv
		}
		g.vertices, g.work = g.work, g.vertices
	}
}

// Cell is a world-aligned spatial-index/tile coordinate. Negative values floor.
type Cell struct{ X, Y int64 }

func CellAt(p Vec, size float64) Cell {
	return Cell{int64(math.Floor(p.X / size)), int64(math.Floor(p.Y / size))}
}

// VisitSegmentCells conservatively covers a tapered capsule without scanning
// its diagonal bounding rectangle. False requests an overflow record instead.
func VisitSegmentCells(a, b Point, size float64, visit func(Cell)) bool {
	if !finite(size) || size <= 0 {
		return false
	}
	c, d := CellAt(a.Position, size), CellAt(b.Position, size)
	dx, dy := math.Abs(float64(d.X)-float64(c.X)), math.Abs(float64(d.Y)-float64(c.Y))
	n := max(dx, dy)
	pad := math.Ceil(max(a.Radius, b.Radius)/size) + 1
	if n > 4096 || pad > 16 || math.Abs(a.Position.X/size) > 1e15 || math.Abs(a.Position.Y/size) > 1e15 || math.Abs(b.Position.X/size) > 1e15 || math.Abs(b.Position.Y/size) > 1e15 {
		return false
	}
	steps := max(1, int(n)*2)
	p := int64(pad)
	for i := 0; i <= steps; i++ {
		v := CellAt(mix(a.Position, b.Position, float64(i)/float64(steps)), size)
		for y := v.Y - p; y <= v.Y+p; y++ {
			for x := v.X - p; x <= v.X+p; x++ {
				visit(Cell{x, y})
			}
		}
	}
	return true
}
