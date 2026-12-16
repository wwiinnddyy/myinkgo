package myinkgo

import "math"

type BrushKind uint8

const (
	Pen BrushKind = iota
	Highlighter
)

type Smoothing uint8

const (
	SmoothingOff Smoothing = iota
	SmoothingNatural
)

type MissingPressure uint8

const (
	SpeedPressure MissingPressure = iota
	ConstantPressure
)

// Color is straight (not premultiplied) sRGB and alpha.
type Color struct{ R, G, B, A uint8 }

// Brush is copied at the start of a stroke. Width is in document DIPs.
type Brush struct {
	Kind               BrushKind
	Color              Color
	Width              float64
	MinFraction, Gamma float64
	Smoothing          Smoothing
	MissingPressure    MissingPressure
}

func DefaultPen() Brush {
	return Brush{Pen, Color{24, 34, 52, 255}, 5, .12, .7, SmoothingNatural, SpeedPressure}
}
func DefaultHighlighter() Brush {
	b := DefaultPen()
	b.Kind = Highlighter
	b.Color = Color{255, 205, 40, 100}
	b.Width = 20
	return b
}
func (b Brush) Validate() error {
	if b.Kind > Highlighter || b.Smoothing > SmoothingNatural || b.MissingPressure > ConstantPressure || !finite(b.Width) || b.Width <= 0 || !finite(b.MinFraction) || b.MinFraction < 0 || b.MinFraction > 1 || !finite(b.Gamma) || b.Gamma <= 0 {
		return ErrInvalid
	}
	return nil
}
func (b Brush) Radius(pressure float64) float64 {
	if b.Kind == Highlighter {
		return b.Width / 2
	}
	return b.Width / 2 * (b.MinFraction + (1-b.MinFraction)*math.Pow(clamp(pressure, 0, 1), b.Gamma))
}
