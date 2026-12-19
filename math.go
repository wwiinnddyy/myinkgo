// Package myinkgo provides editable, renderer-independent digital ink.
// Mutable objects have one owner. Strokes and snapshots are immutable.
package myinkgo

import (
	"errors"
	"math"
)

var ErrInvalid = errors.New("myinkgo: invalid input")
var ErrActive = errors.New("myinkgo: a gesture or transaction is active")

// Vec is a position or displacement in document DIPs.
type Vec struct{ X, Y float64 }

func (v Vec) Add(w Vec) Vec         { return Vec{v.X + w.X, v.Y + w.Y} }
func (v Vec) Sub(w Vec) Vec         { return Vec{v.X - w.X, v.Y - w.Y} }
func (v Vec) Mul(s float64) Vec     { return Vec{v.X * s, v.Y * s} }
func (v Vec) Dot(w Vec) float64     { return v.X*w.X + v.Y*w.Y }
func (v Vec) Cross(w Vec) float64   { return v.X*w.Y - v.Y*w.X }
func (v Vec) Length() float64       { return math.Hypot(v.X, v.Y) }
func (v Vec) Valid() bool           { return finite(v.X) && finite(v.Y) }
func finite(v float64) bool         { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func lerp(a, b, t float64) float64  { return a + (b-a)*t }
func mix(a, b Vec, t float64) Vec   { return Vec{lerp(a.X, b.X, t), lerp(a.Y, b.Y, t)} }
func clamp(v, a, b float64) float64 { return max(a, min(b, v)) }

// Rect is a closed axis-aligned rectangle; EmptyRect is the union identity.
type Rect struct{ Min, Max Vec }

func EmptyRect() Rect { return Rect{Vec{math.Inf(1), math.Inf(1)}, Vec{math.Inf(-1), math.Inf(-1)}} }
func Rectangle(a, b Vec) Rect {
	return Rect{Vec{min(a.X, b.X), min(a.Y, b.Y)}, Vec{max(a.X, b.X), max(a.Y, b.Y)}}
}
func (r Rect) Empty() bool { return r.Min.X > r.Max.X || r.Min.Y > r.Max.Y }
func (r Rect) Valid() bool { return !r.Empty() && r.Min.Valid() && r.Max.Valid() }
func (r Rect) Expand(d float64) Rect {
	if r.Empty() {
		return r
	}
	return Rect{r.Min.Sub(Vec{d, d}), r.Max.Add(Vec{d, d})}
}
func (r Rect) Union(s Rect) Rect {
	if r.Empty() {
		return s
	}
	if s.Empty() {
		return r
	}
	return Rect{Vec{min(r.Min.X, s.Min.X), min(r.Min.Y, s.Min.Y)}, Vec{max(r.Max.X, s.Max.X), max(r.Max.Y, s.Max.Y)}}
}
func (r Rect) Intersects(s Rect) bool {
	return !r.Empty() && !s.Empty() && r.Min.X <= s.Max.X && r.Max.X >= s.Min.X && r.Min.Y <= s.Max.Y && r.Max.Y >= s.Min.Y
}
func (r Rect) Contains(v Vec) bool {
	return v.X >= r.Min.X && v.X <= r.Max.X && v.Y >= r.Min.Y && v.Y <= r.Max.Y
}
func (r Rect) Center() Vec { return mix(r.Min, r.Max, .5) }
func (r Rect) Width() float64 {
	if r.Empty() {
		return 0
	}
	return r.Max.X - r.Min.X
}
func (r Rect) Height() float64 {
	if r.Empty() {
		return 0
	}
	return r.Max.Y - r.Min.Y
}
func distanceToSegment(p, a, b Vec) (float64, float64) {
	d := b.Sub(a)
	n := d.Dot(d)
	t := 0.0
	if n > 0 {
		t = clamp(p.Sub(a).Dot(d)/n, 0, 1)
	}
	return p.Sub(mix(a, b, t)).Length(), t
}
