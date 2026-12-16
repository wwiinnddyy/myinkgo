package myinkgo

import "math"

// Sample.Time is a nondecreasing source timestamp in milliseconds. A builder
// subtracts the first timestamp. PressureKnown distinguishes zero from absence.
type Sample struct {
	Position            Vec
	Time, Pressure      float64
	PressureKnown       bool
	TiltX, TiltY, Twist float64
}

func (s Sample) Validate() error {
	if !s.Position.Valid() || !finite(s.Time) || !finite(s.Pressure) || s.Pressure < 0 || s.Pressure > 1 || !finite(s.TiltX) || !finite(s.TiltY) || !finite(s.Twist) || math.Abs(s.TiltX) > 90 || math.Abs(s.TiltY) > 90 || s.Twist < 0 || s.Twist >= 360 {
		return ErrInvalid
	}
	return nil
}

// Point is authoritative modeled geometry. Radius is never recalculated by edits.
type Point struct {
	Sample
	Radius float64
}

func (p Point) Validate() error {
	if err := p.Sample.Validate(); err != nil {
		return err
	}
	if !finite(p.Radius) || p.Radius < 0 || p.Time < 0 {
		return ErrInvalid
	}
	return nil
}
func interpolatePoint(a, b Point, t float64) Point {
	s := a.Sample
	s.Position = mix(a.Position, b.Position, t)
	s.Time = lerp(a.Time, b.Time, t)
	s.Pressure = lerp(a.Pressure, b.Pressure, t)
	s.TiltX = lerp(a.TiltX, b.TiltX, t)
	s.TiltY = lerp(a.TiltY, b.TiltY, t)
	d := math.Mod(b.Twist-a.Twist+540, 360) - 180
	s.Twist = math.Mod(a.Twist+d*t+360, 360)
	s.PressureKnown = a.PressureKnown && b.PressureKnown
	return Point{s, lerp(a.Radius, b.Radius, t)}
}
