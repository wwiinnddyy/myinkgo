package myinkgo

import "math"

type BrushKind uint8

const (
	Pen BrushKind = iota
	Highlighter
)

type TipKind uint8

const (
	RoundTip TipKind = iota
	ChiselTip
	MarkerTip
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
	Kind                BrushKind
	Color               Color
	Width               float64
	MinFraction, Gamma  float64
	Smoothing           Smoothing
	MissingPressure     MissingPressure
	Tip                 TipKind
	NibAngle, NibAspect float64
	TiltWidthGain       float64 // 0 disables tilt-driven width expansion; valid [0, 3].
	TiltAffectsAngle    bool    // When true on ChiselTip, adds tilt direction angle to NibAngle.
	TwistAffectsAngle   bool    // When true on ChiselTip, adds sample Twist (deg) to NibAngle.
}

func DefaultPen() Brush {
	return Brush{
		Kind: Pen, Tip: RoundTip, Color: Color{24, 34, 52, 255},
		Width: 5, MinFraction: .12, Gamma: .7,
		Smoothing: SmoothingNatural, MissingPressure: SpeedPressure, NibAspect: 1,
	}
}
func DefaultHighlighter() Brush {
	b := DefaultPen()
	b.Kind = Highlighter
	b.Color = Color{255, 205, 40, 100}
	b.Width = 20
	return b
}
func (b Brush) Validate() error {
	if b.Kind > Highlighter || b.Smoothing > SmoothingNatural || b.MissingPressure > ConstantPressure || b.Tip > MarkerTip ||
		!finite(b.Width) || b.Width <= 0 || !finite(b.MinFraction) || b.MinFraction < 0 || b.MinFraction > 1 || !finite(b.Gamma) || b.Gamma <= 0 ||
		!finite(b.NibAngle) || b.NibAngle < -180 || b.NibAngle > 180 || !finite(b.NibAspect) || b.NibAspect < 0 || b.NibAspect > 1 || b.NibAspect != 0 && b.NibAspect < .05 ||
		!finite(b.TiltWidthGain) || b.TiltWidthGain < 0 || b.TiltWidthGain > 3 {
		return ErrInvalid
	}
	return nil
}

// Radius returns the round-tip radius for pressure. Directional nibs are
// calibrated by RadiusAt when the modeler knows the current stroke direction.
func (b Brush) Radius(pressure float64) float64 { return b.RadiusAt(pressure, Vec{}) }

// RadiusAt returns the pressure radius adjusted for a directional nib. NibAngle
// is its long-axis angle, clockwise from +X, in document coordinates.
func (b Brush) RadiusAt(pressure float64, direction Vec) float64 {
	return b.radiusCore(pressure, direction, 0, false, 0, 0, 0)
}

// RadiusForSample returns the effective radius for a sample, including optional
// tilt-driven width expansion and tilt/twist-modulated nib angle.
func (b Brush) RadiusForSample(s Sample, direction Vec) float64 {
	return b.radiusCore(s.Pressure, direction, 0, false, s.TiltX, s.TiltY, s.Twist)
}

func (b Brush) effectiveNibAngle(tiltX, tiltY, twist float64) float64 {
	angle := b.NibAngle
	if b.TiltAffectsAngle && (tiltX != 0 || tiltY != 0) {
		angle += math.Atan2(tiltY, tiltX) * 180 / math.Pi
	}
	if b.TwistAffectsAngle {
		angle += twist
	}
	return angle
}

func (b Brush) tiltWidthFactor(tiltX, tiltY float64) float64 {
	if b.TiltWidthGain <= 0 || (tiltX == 0 && tiltY == 0) {
		return 1
	}
	mag := clamp(math.Hypot(tiltX, tiltY)/90, 0, 1)
	return 1 + b.TiltWidthGain*mag
}

func (b Brush) radiusCore(pressure float64, direction Vec, missing float64, useMissing bool, tiltX, tiltY, twist float64) float64 {
	radius := b.Width / 2
	if b.Kind != Highlighter && b.Tip != MarkerTip {
		if useMissing {
			if b.MissingPressure != ConstantPressure {
				radius *= missing
			}
		} else {
			radius *= b.MinFraction + (1-b.MinFraction)*math.Pow(clamp(pressure, 0, 1), b.Gamma)
		}
	}
	radius *= b.tiltWidthFactor(tiltX, tiltY)
	if b.Tip != ChiselTip || direction.X == 0 && direction.Y == 0 {
		return radius
	}
	aspect := b.NibAspect
	if aspect == 0 {
		aspect = 1
	}
	delta := math.Atan2(direction.Y, direction.X) - b.effectiveNibAngle(tiltX, tiltY, twist)*math.Pi/180
	along := math.Cos(delta)
	across := math.Sin(delta)
	return radius * math.Hypot(aspect*along, across)
}

func (b Brush) hasNonDefaultNib() bool {
	return b.Tip != RoundTip || b.NibAngle != 0 || b.NibAspect != 0 && b.NibAspect != 1
}

func (b Brush) hasNonDefaultDynamics() bool {
	return b.TiltWidthGain != 0 || b.TiltAffectsAngle || b.TwistAffectsAngle
}

func (b Brush) normalized() Brush {
	if b.NibAspect == 0 {
		b.NibAspect = 1
	}
	return b
}
