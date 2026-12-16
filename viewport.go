package myinkgo

import "math"

// Viewport maps world DIPs into element-local DIPs. It never changes content.
type Viewport struct {
	Translation Vec
	Scale       float64
}

func DefaultViewport() Viewport { return Viewport{Scale: 1} }
func (v Viewport) Validate() error {
	if !v.Translation.Valid() || !finite(v.Scale) || v.Scale <= 0 {
		return ErrInvalid
	}
	return nil
}
func (v Viewport) WorldToScreen(p Vec) Vec { return p.Mul(v.Scale).Add(v.Translation) }
func (v Viewport) ScreenToWorld(p Vec) Vec { return p.Sub(v.Translation).Mul(1 / v.Scale) }
func (v Viewport) ZoomAt(anchor Vec, factor, minimum, maximum float64) (Viewport, error) {
	if v.Validate() != nil || !anchor.Valid() || !finite(factor) || factor <= 0 || !finite(minimum) || minimum <= 0 || !finite(maximum) || maximum < minimum {
		return v, ErrInvalid
	}
	world := v.ScreenToWorld(anchor)
	v.Scale = clamp(v.Scale*factor, minimum, maximum)
	v.Translation = anchor.Sub(world.Mul(v.Scale))
	if v.Validate() != nil {
		return Viewport{}, ErrInvalid
	}
	return v, nil
}
func FitViewport(bounds Rect, size Vec, margin, minimum, maximum float64) (Viewport, error) {
	if !size.Valid() || size.X <= 0 || size.Y <= 0 || !finite(margin) || margin < 0 || !finite(minimum) || minimum <= 0 || !finite(maximum) || maximum < minimum {
		return Viewport{}, ErrInvalid
	}
	if bounds.Empty() {
		return DefaultViewport(), nil
	}
	if !bounds.Valid() {
		return Viewport{}, ErrInvalid
	}
	scale := maximum
	if bounds.Width() > 0 {
		scale = min(scale, max(1, size.X-2*margin)/bounds.Width())
	}
	if bounds.Height() > 0 {
		scale = min(scale, max(1, size.Y-2*margin)/bounds.Height())
	}
	scale = clamp(scale, minimum, maximum)
	v := Viewport{Translation: size.Mul(.5).Sub(bounds.Center().Mul(scale)), Scale: scale}
	if v.Validate() != nil || math.IsNaN(v.Scale) {
		return Viewport{}, ErrInvalid
	}
	return v, nil
}
