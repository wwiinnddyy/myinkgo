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
	FountainTip
	BrushPenTip
	PencilTip
	BallpointTip
)

type CapStyle uint8

const (
	RoundCap CapStyle = iota
	FlatCap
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
	CapStyle            CapStyle
	NibAngle, NibAspect float64
	TaperStart          float64 // 0 disables start taper; valid [0, 1].
	TaperEnd            float64 // 0 disables end taper; valid [0, 1].
	VelocityWidth       float64 // [-0.8, 0.8]: negative thins at high speed, positive widens.
	TiltWidthGain       float64 // 0 disables tilt-driven width expansion; valid [0, 3].
	TiltAspectGain      float64 // 0 disables tilt-driven nib flattening; valid [0, 1].
	TiltAffectsAngle    bool    // When true on directional tips, adds tilt direction angle to NibAngle.
	TwistAffectsAngle   bool    // When true on directional tips, adds sample Twist (deg) to NibAngle.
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
	if b.Kind > Highlighter || b.Smoothing > SmoothingNatural || b.MissingPressure > ConstantPressure || b.Tip > BallpointTip || b.CapStyle > FlatCap ||
		!finite(b.Width) || b.Width <= 0 || !finite(b.MinFraction) || b.MinFraction < 0 || b.MinFraction > 1 || !finite(b.Gamma) || b.Gamma <= 0 ||
		!finite(b.NibAngle) || b.NibAngle < -180 || b.NibAngle > 180 || !finite(b.NibAspect) || b.NibAspect < 0 || b.NibAspect > 1 || b.NibAspect != 0 && b.NibAspect < .05 ||
		!finite(b.TaperStart) || b.TaperStart < 0 || b.TaperStart > 1 || !finite(b.TaperEnd) || b.TaperEnd < 0 || b.TaperEnd > 1 ||
		!finite(b.VelocityWidth) || b.VelocityWidth < -.8 || b.VelocityWidth > .8 ||
		!finite(b.TiltWidthGain) || b.TiltWidthGain < 0 || b.TiltWidthGain > 3 ||
		!finite(b.TiltAspectGain) || b.TiltAspectGain < 0 || b.TiltAspectGain > 1 {
		return ErrInvalid
	}
	return nil
}

// TipContext supplies sample and stroke kinematics to a custom TipProfile.
type TipContext struct {
	Brush     Brush
	Sample    Sample
	Direction Vec
	Speed     float64 // input DIPs/second
	Base      float64 // radius after standard nib/pressure/tilt evaluation
}

// TipProfile allows callers to plug custom nib width curves into StrokeBuilder
// or Editor without breaking Brush comparability or serialization.
type TipProfile func(TipContext) float64

// Radius returns the round-tip radius for pressure. Directional nibs are
// calibrated by RadiusAt when the modeler knows the current stroke direction.
func (b Brush) Radius(pressure float64) float64 { return b.RadiusAt(pressure, Vec{}) }

// RadiusAt returns the pressure radius adjusted for a directional nib. NibAngle
// is its long-axis angle, clockwise from +X, in document coordinates.
func (b Brush) RadiusAt(pressure float64, direction Vec) float64 {
	return b.radiusCore(pressure, direction, 0, false, 0, 0, 0, 0)
}

// RadiusForSample returns the effective radius for a sample, including nib
// character, velocity modulation, tilt width/aspect expansion, and angle twist.
func (b Brush) RadiusForSample(s Sample, direction Vec) float64 {
	return b.radiusCore(s.Pressure, direction, 0, false, s.TiltX, s.TiltY, s.Twist, 0)
}

func (b Brush) isDirectional() bool {
	return b.Tip == ChiselTip || b.Tip == FountainTip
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

func (b Brush) effectiveTiltGain() float64 {
	if b.TiltWidthGain > 0 {
		return b.TiltWidthGain
	}
	switch b.Tip {
	case BrushPenTip:
		return 0.65
	case PencilTip:
		return 1.2
	default:
		return 0
	}
}

func (b Brush) effectiveVelocityWidth() float64 {
	if b.VelocityWidth != 0 {
		return b.VelocityWidth
	}
	switch b.Tip {
	case FountainTip:
		return -0.25
	case BrushPenTip:
		return -0.45
	default:
		return 0
	}
}

func (b Brush) effectiveTaperStart() float64 {
	if b.TaperStart > 0 {
		return b.TaperStart
	}
	switch b.Tip {
	case FountainTip:
		return 0.25
	case BrushPenTip:
		return 0.55
	default:
		return 0
	}
}

func (b Brush) effectiveTaperEnd() float64 {
	if b.TaperEnd > 0 {
		return b.TaperEnd
	}
	switch b.Tip {
	case FountainTip:
		return 0.35
	case BrushPenTip:
		return 0.75
	default:
		return 0
	}
}

func (b Brush) effectiveAspect(tiltX, tiltY float64) float64 {
	aspect := b.NibAspect
	if aspect == 0 {
		aspect = 1
	}
	if b.Tip == FountainTip && aspect == 1 {
		aspect = 0.38
	}
	if b.TiltAspectGain > 0 && (tiltX != 0 || tiltY != 0) {
		mag := clamp(math.Hypot(tiltX, tiltY)/90, 0, 1)
		aspect = max(.05, aspect*(1-b.TiltAspectGain*0.75*mag))
	}
	return aspect
}

func (b Brush) tiltWidthFactor(tiltX, tiltY float64) float64 {
	gain := b.effectiveTiltGain()
	if gain <= 0 || (tiltX == 0 && tiltY == 0) {
		return 1
	}
	mag := clamp(math.Hypot(tiltX, tiltY)/90, 0, 1)
	return 1 + gain*mag
}

func (b Brush) radiusCore(pressure float64, direction Vec, missing float64, useMissing bool, tiltX, tiltY, twist, speed float64) float64 {
	radius := b.Width / 2
	switch b.Tip {
	case PencilTip:
		radius *= 0.78
	case BallpointTip:
		radius *= 0.85
	case BrushPenTip:
		radius *= 1.15
	}
	if b.Kind != Highlighter && b.Tip != MarkerTip {
		if useMissing {
			if b.MissingPressure != ConstantPressure {
				radius *= missing
			}
		} else {
			p := clamp(pressure, 0, 1)
			minF, gamma := b.MinFraction, b.Gamma
			switch b.Tip {
			case BrushPenTip:
				minF *= 0.5
				gamma = max(0.55, gamma*1.2)
			case PencilTip:
				minF = min(minF, 0.15)
				gamma = max(gamma, 1.45)
			case BallpointTip:
				minF = max(minF, 0.72)
				gamma = 1.0
			}
			radius *= minF + (1-minF)*math.Pow(p, gamma)
			if vw := b.effectiveVelocityWidth(); vw != 0 && speed > 0 {
				s := clamp(speed/1000, 0, 1)
				radius *= clamp(1+vw*s, 0.35, 1.85)
			}
		}
	}
	radius *= b.tiltWidthFactor(tiltX, tiltY)
	if !b.isDirectional() {
		return radius
	}
	aspect := b.effectiveAspect(tiltX, tiltY)
	if direction.X == 0 && direction.Y == 0 {
		// Before stroke direction is known, use the directional nib's
		// configured angle along +X? No — use the geometric mean width so
		// pen-down never spawns an oversized round lollipop dot.
		return radius * math.Sqrt(aspect)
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

func (b Brush) hasNonDefaultStyle() bool {
	return b.TaperStart != 0 || b.TaperEnd != 0 || b.VelocityWidth != 0 || b.TiltAspectGain != 0 || b.CapStyle != RoundCap
}

func (b Brush) normalized() Brush {
	if b.NibAspect == 0 {
		b.NibAspect = 1
	}
	return b
}
