package myinkgo

import (
	"math"
	"slices"
)

// EraseMode selects removal of intersected strokes or intersected path intervals.
type EraseMode uint8

const (
	EraseWhole EraseMode = iota
	ErasePartial
)

// Eraser is a swept circular nib in world coordinates. A stationary sweep is a disc.
type Eraser struct {
	From, To Vec
	Radius   float64
	Mode     EraseMode
}

func (e Eraser) Validate() error {
	if !e.From.Valid() || !e.To.Valid() || !finite(e.Radius) || e.Radius < 0 || e.Mode > ErasePartial {
		return ErrInvalid
	}
	return nil
}

type eraseInterval struct{ lo, hi float64 }

// A projection has at most three pieces, each with at most two quadratic
// intervals. Fixed scratch avoids growable per-segment buffers in hit tests.
type eraseIntervals struct {
	values [6]eraseInterval
	count  int
}

func (v *eraseIntervals) add(x eraseInterval) {
	if v.count != 0 && x.lo <= v.values[v.count-1].hi {
		v.values[v.count-1].hi = max(v.values[v.count-1].hi, x.hi)
		return
	}
	v.values[v.count] = x
	v.count++
}

// StrokeIntersectsEraser tests the actual variable-radius ink, including tangencies.
func StrokeIntersectsEraser(s *Stroke, e Eraser) (bool, error) {
	if s == nil || len(s.points) == 0 || e.Validate() != nil {
		return false, ErrInvalid
	}
	return strokeTouchesSweep(s, e), nil
}

func strokeTouchesSweep(s *Stroke, e Eraser) bool {
	if len(s.points) == 1 {
		return segmentEraseIntervals(s.points[0], s.points[0], e).count != 0
	}
	for i := 1; i < len(s.points); i++ {
		if segmentEraseIntervals(s.points[i-1], s.points[i], e).count != 0 {
			return true
		}
	}
	return false
}

// EraseStroke preserves untouched identities. Partial edits replace removed
// parameter intervals with immutable fragments in path order. Cut endpoints are
// retained as closed fragment caps; isolated, zero-measure tangencies are a no-op
// in partial mode (but a hit in whole mode). Repeating a tangent therefore does
// not manufacture fragments. Fragment radii and attributes are interpolated,
// never remodeled; raw provenance is omitted because cuts change its mapping.
// nextID is called only for surviving changed fragments, after input and output
// geometry validation. An error returns no partial result; consumed IDs need not
// be reused by the caller.
func EraseStroke(s *Stroke, e Eraser, nextID func() (StrokeID, error)) ([]*Stroke, error) {
	if s == nil || len(s.points) == 0 || e.Validate() != nil {
		return nil, ErrInvalid
	}
	if e.Mode == EraseWhole || len(s.points) == 1 {
		if strokeTouchesSweep(s, e) {
			return nil, nil
		}
		return []*Stroke{s}, nil
	}
	var removed []eraseInterval
	for i := 1; i < len(s.points); i++ {
		intervals := segmentEraseIntervals(s.points[i-1], s.points[i], e)
		for _, v := range intervals.values[:intervals.count] {
			if v.lo < v.hi {
				removed = appendEraseInterval(removed, eraseInterval{float64(i-1) + v.lo, float64(i-1) + v.hi})
			}
		}
	}
	if len(removed) == 0 {
		return []*Stroke{s}, nil
	}
	end := float64(len(s.points) - 1)
	var kept []eraseInterval
	cursor := 0.0
	for _, v := range removed {
		if cursor < v.lo {
			kept = append(kept, eraseInterval{cursor, v.lo})
		}
		cursor = v.hi
	}
	if cursor < end {
		kept = append(kept, eraseInterval{cursor, end})
	}
	if len(kept) == 0 {
		return nil, nil
	}
	if nextID == nil {
		return nil, ErrInvalid
	}
	points := make([][]Point, len(kept))
	for i, v := range kept {
		points[i] = fragmentPoints(s.points, v)
		if validateStroke(s.id, s.group, s.brush, points[i], nil) != nil {
			return nil, ErrInvalid
		}
	}
	ids := make([]StrokeID, len(kept))
	seen := make(map[StrokeID]struct{}, len(kept))
	for i := range ids {
		id, err := nextID()
		if err != nil {
			return nil, err
		}
		_, duplicate := seen[id]
		if id == 0 || uint64(id) == math.MaxUint64 || id == s.id || duplicate {
			return nil, ErrInvalid
		}
		seen[id] = struct{}{}
		ids[i] = id
	}
	out := make([]*Stroke, len(kept))
	for i := range out {
		out[i] = ownedStroke(ids[i], s.group, s.brush, points[i], nil)
	}
	return out, nil
}

func fragmentPoints(points []Point, v eraseInterval) []Point {
	at := func(t float64) Point {
		i := int(t)
		if i == len(points)-1 || t == float64(i) {
			return points[i]
		}
		return editInterpolatePoint(points[i], points[i+1], t-float64(i))
	}
	out := make([]Point, 0, int(v.hi)-int(v.lo)+2)
	out = append(out, at(v.lo))
	for i := int(v.lo) + 1; float64(i) < v.hi; i++ {
		out = append(out, points[i])
	}
	if v.hi != v.lo {
		out = append(out, at(v.hi))
	}
	return out
}

func editInterpolatePoint(a, b Point, t float64) Point {
	if t == 0 {
		return a
	}
	if t == 1 {
		return b
	}
	p := interpolatePoint(a, b, t)
	// Weighted positions avoid overflowing b-a for opposite large coordinates.
	p.Position = a.Position.Mul(1 - t).Add(b.Position.Mul(t))
	return p
}

func appendEraseInterval(v []eraseInterval, x eraseInterval) []eraseInterval {
	if len(v) != 0 && x.lo <= v[len(v)-1].hi {
		v[len(v)-1].hi = max(v[len(v)-1].hi, x.hi)
		return v
	}
	return append(v, x)
}

// segmentEraseIntervals solves |a+t(b-a)-closest(eraser)|² <= (r(t)+R)².
// Projection breakpoints make closest affine on each piece, so each inequality
// is quadratic. Local normalization bounds coefficients even for huge inputs.
func segmentEraseIntervals(a, b Point, e Eraser) eraseIntervals {
	p, d, sweep := a.Position.Sub(e.From), b.Position.Sub(a.Position), e.To.Sub(e.From)
	r0, r1, er := a.Radius, b.Radius, e.Radius
	if !p.Valid() || !d.Valid() || !sweep.Valid() {
		scale := max(math.Abs(a.Position.X), math.Abs(a.Position.Y), math.Abs(b.Position.X), math.Abs(b.Position.Y), math.Abs(e.From.X), math.Abs(e.From.Y), math.Abs(e.To.X), math.Abs(e.To.Y), r0, r1, er)
		pa, pb := Vec{a.Position.X / scale, a.Position.Y / scale}, Vec{b.Position.X / scale, b.Position.Y / scale}
		from, to := Vec{e.From.X / scale, e.From.Y / scale}, Vec{e.To.X / scale, e.To.Y / scale}
		p, d, sweep = pa.Sub(from), pb.Sub(pa), to.Sub(from)
		r0, r1, er = r0/scale, r1/scale, er/scale
	}
	scale := max(math.Abs(p.X), math.Abs(p.Y), math.Abs(d.X), math.Abs(d.Y), math.Abs(sweep.X), math.Abs(sweep.Y), r0, r1, er)
	if scale == 0 {
		return eraseIntervals{values: [6]eraseInterval{{0, 1}}, count: 1}
	}
	p = Vec{p.X / scale, p.Y / scale}
	d = Vec{d.X / scale, d.Y / scale}
	sweep = Vec{sweep.X / scale, sweep.Y / scale}
	radius, dr := r0/scale+er/scale, r1/scale-r0/scale
	length := sweep.Length()
	unit := Vec{}
	if length != 0 {
		unit = Vec{sweep.X / length, sweep.Y / length}
	}
	projection, velocity := p.Dot(unit), d.Dot(unit)
	breakStorage := [4]float64{0, 1}
	breaks := breakStorage[:2]
	if length != 0 && velocity != 0 {
		for _, t := range [...]float64{-projection / velocity, (length - projection) / velocity} {
			if t > 0 && t < 1 {
				breaks = append(breaks, t)
			}
		}
	}
	slices.Sort(breaks)
	var out eraseIntervals
	for i := 1; i < len(breaks); i++ {
		lo, hi := breaks[i-1], breaks[i]
		v, w := p, d
		midProjection := projection + velocity*(lo+(hi-lo)/2)
		if length != 0 && midProjection >= length {
			v = p.Sub(sweep)
		} else if length != 0 && midProjection > 0 {
			// A scalar cross product avoids subtracting nearly equal projected
			// vectors, and preserves exact zero for identical collinear vectors.
			v = Vec{X: (p.X*sweep.Y - p.Y*sweep.X) / length}
			w = Vec{X: (d.X*sweep.Y - d.Y*sweep.X) / length}
		}
		aa := w.Dot(w) - dr*dr
		bb := 2 * (v.Dot(w) - radius*dr)
		cc := v.Dot(v) - radius*radius
		intervals := quadraticIntervals(aa, bb, cc, lo, hi)
		for _, x := range intervals.values[:intervals.count] {
			out.add(x)
		}
	}
	return out
}

func quadraticIntervals(a, b, c, lo, hi float64) eraseIntervals {
	cutStorage := [4]float64{lo, hi}
	cuts := cutStorage[:2]
	var rootStorage [2]float64
	roots := rootStorage[:0]
	if a == 0 {
		if b != 0 {
			roots = append(roots, -c/b)
		}
	} else {
		disc := math.FMA(-4*a, c, b*b)
		// Permit a few rounding ulps at a double root, not a geometric epsilon.
		if math.Abs(disc) <= 16*(math.Nextafter(1, 2)-1)*(b*b+math.Abs(4*a*c)) {
			disc = 0
		}
		if disc == 0 {
			roots = append(roots, -b/(2*a))
		} else if disc > 0 {
			q := -.5 * (b + math.Copysign(math.Sqrt(disc), b))
			roots = append(roots, q/a, c/q)
		}
	}
	for i, root := range roots {
		if !finite(root) {
			continue
		}
		ulp := 32 * (math.Nextafter(1, 2) - 1) * max(1, math.Abs(root))
		if math.Abs(root-lo) <= ulp {
			root = lo
		} else if math.Abs(root-hi) <= ulp {
			root = hi
		}
		roots[i] = root
		if root >= lo && root <= hi {
			cuts = append(cuts, root)
		}
	}
	slices.Sort(cuts)
	cuts = slices.Compact(cuts)
	value := func(t float64) float64 { return math.FMA(math.FMA(a, t, b), t, c) }
	var out eraseIntervals
	for i, t := range cuts {
		isRoot := slices.Contains(roots, t)
		if isRoot || value(t) <= 0 {
			out.add(eraseInterval{t, t})
		}
		if i+1 < len(cuts) && value(t+(cuts[i+1]-t)/2) <= 0 {
			out.add(eraseInterval{t, cuts[i+1]})
		}
	}
	return out
}

// Transform is a positive uniform scale and counterclockwise rotation (radians)
// about Pivot, followed by Translation. Device attributes are not rotated.
type Transform struct {
	Pivot, Translation Vec
	Scale, Rotation    float64
}

func IdentityTransform() Transform { return Transform{Scale: 1} }

func (t Transform) Validate() error {
	if !t.Pivot.Valid() || !t.Translation.Valid() || !finite(t.Scale) || t.Scale <= 0 || !finite(t.Rotation) {
		return ErrInvalid
	}
	return nil
}

// TransformStroke preserves identity and paint group, scaling authoritative
// radii and nominal width. Retained raw positions receive the same transform;
// sample times, pressure, angles and provenance correspondence are preserved.
// A no-op returns s. All output is validated before a new revision is allocated.
func TransformStroke(s *Stroke, t Transform) (*Stroke, error) {
	if s == nil || len(s.points) == 0 || t.Validate() != nil {
		return nil, ErrInvalid
	}
	if t.Scale == 1 && t.Rotation == 0 && t.Translation == (Vec{}) {
		return s, nil
	}
	sine, cosine := math.Sincos(t.Rotation)
	position := func(p Vec) Vec {
		p = p.Sub(t.Pivot).Mul(t.Scale)
		return Vec{cosine*p.X - sine*p.Y, sine*p.X + cosine*p.Y}.Add(t.Pivot).Add(t.Translation)
	}
	brush := s.brush
	brush.Width *= t.Scale
	points := make([]Point, len(s.points))
	for i, p := range s.points {
		p.Position = position(p.Position)
		p.Radius *= t.Scale
		points[i] = p
	}
	var raw []Sample
	if len(s.raw) != 0 {
		raw = make([]Sample, len(s.raw))
		for i, sample := range s.raw {
			sample.Position = position(sample.Position)
			raw[i] = sample
		}
	}
	if err := validateStroke(s.id, s.group, brush, points, raw); err != nil {
		return nil, err
	}
	return ownedStroke(s.id, s.group, brush, points, raw), nil
}
