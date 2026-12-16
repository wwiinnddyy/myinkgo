package myinkgo

import (
	"iter"
	"math"
	"slices"
	"sync/atomic"
)

type StrokeID uint64
type PaintGroupID uint64

var geometrySerial atomic.Uint64

// Stroke owns immutable modeled points. Returned values/iterators never expose
// writable backing storage. PaintGroup identifies one original coat of ink.
type Stroke struct {
	id       StrokeID
	group    PaintGroupID
	brush    Brush
	points   []Point
	raw      []Sample
	bounds   Rect
	revision uint64
}

func NewStroke(id StrokeID, group PaintGroupID, brush Brush, points []Point, raw []Sample) (*Stroke, error) {
	brush = brush.normalized()
	if err := validateStroke(id, group, brush, points, raw); err != nil {
		return nil, err
	}
	return ownedStroke(id, group, brush, slices.Clone(points), slices.Clone(raw)), nil
}
func validateStroke(id StrokeID, group PaintGroupID, b Brush, pts []Point, raw []Sample) error {
	if id == 0 || group == 0 || uint64(id) == math.MaxUint64 || uint64(group) == math.MaxUint64 || len(pts) == 0 {
		return ErrInvalid
	}
	if err := b.Validate(); err != nil {
		return err
	}
	last := -1.0
	for _, p := range pts {
		if p.Validate() != nil || p.Time < last {
			return ErrInvalid
		}
		last = p.Time
	}
	last = math.Inf(-1)
	for _, s := range raw {
		if s.Validate() != nil || s.Time < last {
			return ErrInvalid
		}
		last = s.Time
	}
	return nil
}
func ownedStroke(id StrokeID, g PaintGroupID, b Brush, pts []Point, raw []Sample) *Stroke {
	b = b.normalized()
	s := &Stroke{id: id, group: g, brush: b, points: pts, raw: raw, revision: geometrySerial.Add(1), bounds: EmptyRect()}
	for _, p := range pts {
		s.bounds = s.bounds.Union(Rectangle(p.Position, p.Position).Expand(p.Radius))
	}
	return s
}
func (s *Stroke) ID() StrokeID             { return s.id }
func (s *Stroke) PaintGroup() PaintGroupID { return s.group }
func (s *Stroke) Brush() Brush             { return s.brush }
func (s *Stroke) Revision() uint64         { return s.revision }
func (s *Stroke) Bounds() Rect             { return s.bounds }
func (s *Stroke) PointCount() int          { return len(s.points) }
func (s *Stroke) PointAt(i int) Point      { return s.points[i] }
func (s *Stroke) Points() iter.Seq[Point]  { return slices.Values(s.points) }
func (s *Stroke) Raw() iter.Seq[Sample]    { return slices.Values(s.raw) }
func (s *Stroke) RawCount() int            { return len(s.raw) }

// Snapshot shares strokes but owns its ordered reference slice.
type Snapshot struct{ strokes []*Stroke }

func NewSnapshot(strokes []*Stroke) (Snapshot, error) {
	seen := make(map[StrokeID]bool, len(strokes))
	groups := make(map[PaintGroupID]Brush)
	var prev PaintGroupID
	for _, s := range strokes {
		if s == nil || validateStroke(s.id, s.group, s.brush, s.points, s.raw) != nil || seen[s.id] {
			return Snapshot{}, ErrInvalid
		}
		seen[s.id] = true
		if b, ok := groups[s.group]; ok {
			if prev != s.group || b.Kind != s.brush.Kind || b.Color != s.brush.Color {
				return Snapshot{}, ErrInvalid
			}
		} else {
			groups[s.group] = s.brush
		}
		prev = s.group
	}
	return Snapshot{slices.Clone(strokes)}, nil
}
func (s Snapshot) Len() int                   { return len(s.strokes) }
func (s Snapshot) StrokeAt(i int) *Stroke     { return s.strokes[i] }
func (s Snapshot) Strokes() iter.Seq[*Stroke] { return slices.Values(s.strokes) }
func (s Snapshot) Bounds() Rect {
	r := EmptyRect()
	for _, v := range s.strokes {
		r = r.Union(v.bounds)
	}
	return r
}
