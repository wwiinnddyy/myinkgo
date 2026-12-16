package myinkgo

import "math"

// HitStroke tests a world-space point with an additional nonnegative tolerance.
// The test uses the union of interpolated-radius discs, not nearest centerline
// distance with a radius sampled only at that nearest point.
func HitStroke(s *Stroke, position Vec, tolerance float64) (bool, error) {
	return StrokeIntersectsEraser(s, Eraser{From: position, To: position, Radius: tolerance})
}

func validSelectionStrokes(strokes []*Stroke) bool {
	for _, s := range strokes {
		if s == nil || len(s.points) == 0 {
			return false
		}
	}
	return true
}

func topmostSelection(strokes []*Stroke, position Vec) []StrokeID {
	for i := len(strokes) - 1; i >= 0; i-- {
		if strokeTouchesSweep(strokes[i], Eraser{From: position, To: position}) {
			return []StrokeID{strokes[i].id}
		}
	}
	return nil
}

// SelectRectangle returns crossing selections in paint order. A zero-width or
// zero-height rectangle is a topmost point hit at its center, not a thin fence.
func SelectRectangle(strokes []*Stroke, region Rect) ([]StrokeID, error) {
	if !region.Valid() || !validSelectionStrokes(strokes) {
		return nil, ErrInvalid
	}
	if region.Min.X == region.Max.X || region.Min.Y == region.Max.Y {
		// Weighted coordinates keep the midpoint finite at extreme positions.
		return topmostSelection(strokes, region.Min.Mul(.5).Add(region.Max.Mul(.5))), nil
	}
	polygon := [...]Vec{region.Min, {X: region.Max.X, Y: region.Min.Y}, region.Max, {X: region.Min.X, Y: region.Max.Y}}
	return selectCrossingPolygon(strokes, polygon[:]), nil
}

// SelectLasso implicitly closes polygon and uses even-odd containment, including
// self-crossing lassos. An empty lasso selects nothing. Fewer than three distinct
// noncollinear vertices fall back to a topmost hit at the vertices' bounds center.
// Invalid input is rejected before any result is returned.
func SelectLasso(strokes []*Stroke, polygon []Vec) ([]StrokeID, error) {
	if !validSelectionStrokes(strokes) {
		return nil, ErrInvalid
	}
	bounds := EmptyRect()
	for _, p := range polygon {
		if !p.Valid() {
			return nil, ErrInvalid
		}
		bounds = bounds.Union(Rectangle(p, p))
	}
	if len(polygon) == 0 {
		return nil, nil
	}
	if degenerateLasso(polygon) {
		return topmostSelection(strokes, bounds.Min.Mul(.5).Add(bounds.Max.Mul(.5))), nil
	}
	return selectCrossingPolygon(strokes, polygon), nil
}

func degenerateLasso(polygon []Vec) bool {
	if len(polygon) < 3 {
		return true
	}
	base := polygon[0]
	var direction Vec
	for _, p := range polygon[1:] {
		v := normalizedDifference(p, base)
		if v == (Vec{}) {
			continue
		}
		if direction == (Vec{}) {
			direction = v
		} else if direction.X*v.Y-direction.Y*v.X != 0 {
			return false
		}
	}
	return true
}

func normalizedDifference(a, b Vec) Vec {
	v := a.Sub(b)
	if !v.Valid() {
		scale := max(math.Abs(a.X), math.Abs(a.Y), math.Abs(b.X), math.Abs(b.Y))
		v = Vec{a.X/scale - b.X/scale, a.Y/scale - b.Y/scale}
	}
	scale := max(math.Abs(v.X), math.Abs(v.Y))
	if scale == 0 {
		return Vec{}
	}
	return Vec{v.X / scale, v.Y / scale}
}

func selectCrossingPolygon(strokes []*Stroke, polygon []Vec) []StrokeID {
	var out []StrokeID
	for _, s := range strokes {
		hit := false
		// An endpoint inside covers segments wholly inside; boundary tests below
		// cover every crossing and a region enclosed by a wide stroke/disc.
		for _, p := range s.points {
			if evenOddContains(polygon, p.Position) {
				hit = true
				break
			}
		}
		if !hit {
			for i, a := range polygon {
				b := polygon[(i+1)%len(polygon)]
				if strokeTouchesSweep(s, Eraser{From: a, To: b}) {
					hit = true
					break
				}
			}
		}
		if hit {
			out = append(out, s.id)
		}
	}
	return out
}

func evenOddContains(polygon []Vec, p Vec) bool {
	inside := false
	for i, a := range polygon {
		b := polygon[(i+1)%len(polygon)]
		if (a.Y > p.Y) == (b.Y > p.Y) {
			continue
		}
		// Normalize before subtraction: neither huge coordinate differences nor
		// products can overflow the ray/edge intersection predicate.
		scale := max(math.Abs(a.X), math.Abs(a.Y), math.Abs(b.X), math.Abs(b.Y), math.Abs(p.X), math.Abs(p.Y))
		ax, ay := a.X/scale-p.X/scale, a.Y/scale-p.Y/scale
		bx, by := b.X/scale-p.X/scale, b.Y/scale-p.Y/scale
		crossingX := ax + (bx-ax)*(-ay)/(by-ay)
		if crossingX > 0 {
			inside = !inside
		}
	}
	return inside
}
