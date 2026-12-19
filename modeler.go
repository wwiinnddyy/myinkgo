package myinkgo

import (
	"iter"
	"math"
	"slices"
)

// ModelOptions configures an original streaming exponential/critically damped
// spring model, inspired by the streaming contracts of Google's ink-stroke-modeler
// (https://github.com/google/ink-stroke-modeler), not its implementation or units.
// Zero numeric fields select the documented defaults. Times are milliseconds;
// speeds are input DIPs/second. Every nonzero numeric field must be positive.
// The builder and its borrowed views have a single owner.
type ModelOptions struct {
	RetainRaw                  bool
	WorldUnitsPerDIP           float64 // Default 1; captured when the gesture starts.
	WobbleSlowMS               float64 // Default 12, at zero input speed.
	WobbleFastMS               float64 // Default 2, at AdaptiveSpeed and above.
	SpringSlowMS               float64 // Default 12.
	SpringFastMS               float64 // Default 6.
	AdaptiveSpeed              float64 // Default 300 input DIPs/second.
	SampleRate                 float64 // Default 240 Hz; source samples are never downsampled.
	MissingPressureResponseMS  float64 // Default 24.
	MissingPressureMinFraction float64 // Default 0.4, valid (0, 1]. High-speed radius factor without pressure.
	MissingPressureSpeed       float64 // Default 1000 input DIPs/second.
	MaxIntegrationSteps        int     // Default 64, valid [0, 128]. Zero selects default.
	DisablePrediction          bool    // When true, Prediction returns no provisional catch-up tail.
	MaxPredictionSteps         int     // Default 24, valid [0, 64]. Zero selects default.
	PredictionSnapDIP          float64 // Default 0.05 DIP; endpoint snap threshold for catch-up tail.
}

// ModelStats counts work since construction, including across reuse. Steps counts
// authoritative output steps, not the initial dot or replaceable predictions.
// LastSteps is at most MaxIntegrationSteps for Add and at most MaxPredictionSteps
// for Finish. PredictionSteps describes the most recent Prediction call.
type ModelStats struct {
	Samples, Steps             uint64
	LastSteps, PredictionSteps int
}

type modelState struct {
	position, velocity, wobble Vec
	direction                  Vec
	missingFraction            float64
}

type modelCursor struct {
	segment  uint64
	fraction float64
}

// StrokeBuilder incrementally constructs immutable world-space ink. Its brush
// snapshot never changes. Finish transfers ownership of its buffers to a Stroke;
// the next gesture cannot mutate that stroke. Cancel instead reuses scratch space.
// Add and AddBatch reject invalid input without changing the active gesture.
type StrokeBuilder struct {
	brush      Brush
	options    ModelOptions
	interval   float64
	points     []Point
	raw        []Sample
	prediction [64]Point
	state      modelState
	last       Sample
	origin     float64
	active     bool
	// A bounded, forward-only attribute projection window. Entries use elapsed time.
	recent      [128]Sample
	head, count int
	base        uint64
	cursor      modelCursor
	stats       ModelStats
}

// NewStrokeBuilder validates and captures its brush and tuning options.
func NewStrokeBuilder(brush Brush, options ModelOptions) (*StrokeBuilder, error) {
	if err := brush.Validate(); err != nil {
		return nil, err
	}
	fields := []*float64{
		&options.WorldUnitsPerDIP, &options.WobbleSlowMS, &options.WobbleFastMS,
		&options.SpringSlowMS, &options.SpringFastMS, &options.AdaptiveSpeed,
		&options.SampleRate, &options.MissingPressureResponseMS,
		&options.MissingPressureMinFraction, &options.MissingPressureSpeed,
		&options.PredictionSnapDIP,
	}
	defaults := [...]float64{1, 12, 2, 12, 6, 300, 240, 24, .4, 1000, .05}
	for i, p := range fields {
		if *p == 0 {
			*p = defaults[i]
		}
		if !finite(*p) || *p <= 0 || !finite(1 / *p) {
			return nil, ErrInvalid
		}
	}
	if options.MissingPressureMinFraction > 1 {
		return nil, ErrInvalid
	}
	if options.MaxIntegrationSteps == 0 {
		options.MaxIntegrationSteps = 64
	}
	if options.MaxIntegrationSteps < 1 || options.MaxIntegrationSteps > 128 {
		return nil, ErrInvalid
	}
	if options.MaxPredictionSteps == 0 {
		options.MaxPredictionSteps = 24
	}
	if options.MaxPredictionSteps < 1 || options.MaxPredictionSteps > 64 {
		return nil, ErrInvalid
	}
	brush = brush.normalized()
	interval := 1000 / options.SampleRate
	if !finite(interval) || interval <= 0 {
		return nil, ErrInvalid
	}
	return &StrokeBuilder{brush: brush, options: options, interval: interval}, nil
}

// Points returns a value iterator over the current authoritative prefix. Input
// within this gesture only appends; Prediction never modifies this prefix.
// Cancel invalidates outstanding builder iterators. Finish preserves their data.
func (b *StrokeBuilder) Points() iter.Seq[Point] { return slices.Values(b.points) }

// PointCount reports the current authoritative point count, excluding prediction.
func (b *StrokeBuilder) PointCount() int { return len(b.points) }

// PointAt returns a point by value; an out-of-range index panics like a slice.
func (b *StrokeBuilder) PointAt(i int) Point { return b.points[i] }

// LastSample returns the latest accepted source sample, with its original clock.
func (b *StrokeBuilder) LastSample() (Sample, bool) { return b.last, b.active }

// Stats returns cumulative work and the most recent operation's bounded counts.
func (b *StrokeBuilder) Stats() ModelStats { return b.stats }

// Work returns the cumulative authoritative integration/output step count.
func (b *StrokeBuilder) Work() uint64 { return b.stats.Steps }

func validModelTransition(previous, next Sample, origin float64) bool {
	return next.Validate() == nil && next.Time >= previous.Time &&
		finite(next.Time-origin) && finite(next.Time-previous.Time) &&
		next.Position.Sub(previous.Position).Valid() &&
		finite(next.Position.Sub(previous.Position).Length())
}

// AddBatch is equivalent to sequential Add calls. Validation of the entire batch
// precedes mutation; even a numerical-range error rolls back the entire batch.
func (b *StrokeBuilder) AddBatch(samples []Sample) error {
	previous, origin, active := b.last, b.origin, b.active
	for _, s := range samples {
		if !active {
			if s.Validate() != nil {
				return ErrInvalid
			}
			previous, origin, active = s, s.Time, true
		} else {
			if !validModelTransition(previous, s, origin) {
				return ErrInvalid
			}
			previous = s
		}
	}
	if len(samples) == 0 {
		return nil
	}
	// Only bounded model state and slice headers are copied, never the prefix.
	before := *b
	for _, s := range samples {
		if err := b.Add(s); err != nil {
			*b = before
			return err
		}
	}
	return nil
}

// Add accepts one source-clock sample. Only a completely identical latest tuple
// is deduplicated; equal times and stationary attribute changes remain meaningful.
func (b *StrokeBuilder) Add(s Sample) error {
	if s.Validate() != nil {
		return ErrInvalid
	}
	if !b.active {
		b.origin, b.last, b.active = s.Time, s, true
		s.Time = 0
		b.state = modelState{position: s.Position, wobble: s.Position, missingFraction: 1}
		b.recent[0], b.head, b.count, b.base, b.cursor = s, 0, 1, 0, modelCursor{}
		b.points = append(b.points, Point{s, b.radius(s, 1, Vec{})})
		if b.options.RetainRaw {
			b.raw = append(b.raw, s)
		}
		b.stats.Samples++
		b.stats.LastSteps = 0
		return nil
	}
	if !validModelTransition(b.last, s, b.origin) {
		return ErrInvalid
	}
	if s == b.last {
		b.stats.LastSteps = 0
		return nil
	}
	previous := b.last
	previous.Time -= b.origin
	next := s
	next.Time -= b.origin
	dt := next.Time - previous.Time
	state, cursor := b.state, b.cursor
	// Stage the new anchor in the ring; restore its one overwritten slot on error.
	head, count, base := b.head, b.count, b.base
	slot := (head + count) % len(b.recent)
	if count == len(b.recent) {
		slot = head
		b.head = (head + 1) % len(b.recent)
		b.base++
	} else {
		b.count++
	}
	old := b.recent[slot]
	b.recent[slot] = next
	if cursor.segment < b.base {
		cursor = modelCursor{segment: b.base}
	}
	var output [128]Point
	steps := 1
	maxSteps := b.options.MaxIntegrationSteps
	if b.brush.Smoothing == SmoothingNatural && dt > 0 {
		n := math.Ceil(dt / b.interval)
		if n >= float64(maxSteps) {
			steps = maxSteps
		} else {
			steps = max(1, int(n))
		}
	}
	speed := 0.0
	if dt > 0 {
		// Division order avoids overflow for large document coordinates.
		speed = previous.Position.Sub(next.Position).Length() / b.options.WorldUnitsPerDIP / dt * 1000
	}
	adapt := clamp(speed/b.options.AdaptiveSpeed, 0, 1)
	wobbleTau := lerp(b.options.WobbleSlowMS, b.options.WobbleFastMS, adapt)
	springTau := lerp(b.options.SpringSlowMS, b.options.SpringFastMS, adapt)
	missingTarget := lerp(1, b.options.MissingPressureMinFraction, clamp(speed/b.options.MissingPressureSpeed, 0, 1))
	for i := range steps {
		previousOutput := state.position
		t0, t1 := float64(i)/float64(steps), float64(i+1)/float64(steps)
		h := dt / float64(steps)
		if b.brush.Smoothing == SmoothingOff || dt == 0 {
			state.position, state.wobble, state.velocity = next.Position, next.Position, Vec{}
		} else {
			a, z := modelMix(previous.Position, next.Position, t0), modelMix(previous.Position, next.Position, t1)
			w := filterLinear(state.wobble, a, z, h, wobbleTau)
			state.position, state.velocity = springLinear(state.position, state.velocity, state.wobble, w, h, springTau)
			state.wobble = w
		}
		state.missingFraction += (missingTarget - state.missingFraction) * -math.Expm1(-h/b.options.MissingPressureResponseMS)
		attributes := next
		if b.brush.Smoothing == SmoothingNatural && dt > 0 && previous.Position != next.Position {
			attributes, cursor = b.attributes(state.position, cursor)
		} else {
			// A stationary pressure change belongs to the latest contact even while
			// the position filter is still catching up to that contact.
			cursor = modelCursor{segment: b.base + uint64(b.count) - 1}
		}
		attributes.Position = state.position
		attributes.Time = previous.Time*(1-t1) + next.Time*t1
		direction := state.position.Sub(previousOutput)
		if direction.X != 0 || direction.Y != 0 {
			state.direction = direction
		}
		output[i] = Point{attributes, b.radius(attributes, state.missingFraction, state.direction)}
		if output[i].Validate() != nil || !state.velocity.Valid() || !state.wobble.Valid() {
			b.recent[slot], b.head, b.count, b.base = old, head, count, base
			return ErrInvalid
		}
	}
	b.state, b.cursor, b.last = state, cursor, s
	b.points = append(b.points, output[:steps]...)
	if b.options.RetainRaw {
		b.raw = append(b.raw, next)
	}
	b.stats.Samples++
	b.stats.Steps += uint64(steps)
	b.stats.LastSteps = steps
	return nil
}

// modelMix avoids overflowing b-a when interpolating finite coordinates.
func modelMix(a, b Vec, t float64) Vec {
	return Vec{a.X*(1-t) + b.X*t, a.Y*(1-t) + b.Y*t}
}

// filterLinear analytically integrates y'=(anchor-y)/tau for a linear anchor.
func filterLinear(y, a, z Vec, dt, tau float64) Vec {
	h := dt / tau
	var ramp float64
	if h < 1e-3 {
		ramp = h * (.5 + h*(-1.0/6+h*(1.0/24-h/120)))
	} else {
		ramp = 1 + math.Expm1(-h)/h
	}
	return y.Add(a.Sub(y).Mul(-math.Expm1(-h))).Add(z.Sub(a).Mul(ramp))
}

// springLinear is the closed-form solution of x”+2*x'/tau+
// (x-anchor)/tau^2=0 along a linear anchor. Small-h series avoid cancellation;
// large-h coefficients avoid Inf*0 after a long idle interval.
func springLinear(x, velocity, a, z Vec, dt, tau float64) (Vec, Vec) {
	h := dt / tau
	var f, k, e, he float64
	if h > 50 {
		f, k = 1, 1-2/h
	} else {
		e = math.Exp(-h)
		he = h * e
		if h < 1e-3 {
			f = h * h * (.5 + h*(-1.0/3+h*(1.0/8-h/30)))
			k = h * h * (1.0/6 + h*(-1.0/12+h*(1.0/40-h/180)))
		} else {
			f = -math.Expm1(-h) - he
			k = 1 + e + 2*math.Expm1(-h)/h
		}
	}
	delta, offset := z.Sub(a), a.Sub(x)
	next := x.Add(offset.Mul(f)).Add(velocity.Mul(dt * e)).Add(delta.Mul(k))
	v := velocity.Mul(e - he).Add(offset.Mul(he / tau)).Add(delta.Mul(f / dt))
	return next, v
}

func (b *StrokeBuilder) radius(s Sample, missing float64, direction Vec) float64 {
	if s.PressureKnown {
		return b.brush.RadiusForSample(s, direction)
	}
	return b.brush.radiusCore(s.Pressure, direction, missing, true, s.TiltX, s.TiltY, s.Twist)
}

func (b *StrokeBuilder) anchor(sequence uint64) Sample {
	return b.recent[(b.head+int(sequence-b.base))%len(b.recent)]
}

func (b *StrokeBuilder) attributes(position Vec, cursor modelCursor) (Sample, modelCursor) {
	end := b.base + uint64(b.count) - 1
	if b.count == 1 {
		return b.anchor(end), modelCursor{segment: end}
	}
	if cursor.segment >= end {
		return b.anchor(end), cursor
	}
	bestDistance := math.Inf(1)
	best := b.anchor(end)
	chosen := cursor
	for segment := cursor.segment; segment < end; segment++ {
		a, z := b.anchor(segment), b.anchor(segment+1)
		delta := z.Position.Sub(a.Position)
		length := delta.Length()
		t := 1.0
		if length > 0 {
			unit := delta.Mul(1 / length)
			t = clamp(position.Sub(a.Position).Dot(unit)/length, 0, 1)
		}
		if segment == cursor.segment {
			t = max(t, cursor.fraction)
		}
		distance := position.Sub(modelMix(a.Position, z.Position, t)).Length()
		// Prefer newer attributes at coincident anchors, including stationary pressure.
		if distance <= bestDistance {
			bestDistance = distance
			best = modelSample(a, z, t)
			chosen = modelCursor{segment, t}
		}
	}
	return best, chosen
}

func modelSample(a, z Sample, t float64) Sample {
	if t == 0 {
		return a
	}
	if t == 1 {
		return z
	}
	s := interpolatePoint(Point{Sample: a}, Point{Sample: z}, t).Sample
	s.Position = modelMix(a.Position, z.Position, t)
	return s
}

// Prediction returns a read-only borrowed catch-up tail, valid until the next
// builder call. It never modifies authoritative output or feeds back into Add.
// The tail stays on the segment toward the last contact, never beyond it.
func (b *StrokeBuilder) Prediction() []Point {
	if b.options.DisablePrediction {
		b.stats.PredictionSteps = 0
		return nil
	}
	n := b.catchUp(b.prediction[:b.options.MaxPredictionSteps])
	b.stats.PredictionSteps = n
	return b.prediction[:n]
}

func (b *StrokeBuilder) catchUp(output []Point) int {
	if !b.active || b.brush.Smoothing == SmoothingOff {
		return 0
	}
	state, cursor := b.state, b.cursor
	last := b.last
	last.Time -= b.origin
	start := state.position
	delta := last.Position.Sub(start)
	length := delta.Length()
	if length == 0 {
		return 0
	}
	unit := Vec{delta.X / length, delta.Y / length}
	// Work in bounded segment coordinates. Clipping the copied wobble and
	// velocity to this segment is the no-extrapolation policy, not feedback
	// into the real model. Velocity is measured in segment lengths per step.
	wobble := clamp(state.wobble.Sub(start).Dot(unit)/length, 0, 1)
	velocityScale := max(math.Abs(state.velocity.X), math.Abs(state.velocity.Y))
	velocity := 0.0
	if velocityScale > 0 {
		direction := Vec{state.velocity.X / velocityScale, state.velocity.Y / velocityScale}.Dot(unit)
		if direction > 0 {
			velocity = clamp(direction*(velocityScale/length)*b.interval, 0, 1)
		}
	}
	progress := 0.0
	h := b.interval / b.options.SpringSlowMS
	var e, he, hhe, f, k float64
	if h > 50 {
		f, k = 1, 1-2/h
	} else {
		e = math.Exp(-h)
		he, hhe = h*e, h*h*e
		if h < 1e-3 {
			f = h * h * (.5 + h*(-1.0/3+h*(1.0/8-h/30)))
			k = h * h * (1.0/6 + h*(-1.0/12+h*(1.0/40-h/180)))
		} else {
			f = -math.Expm1(-h) - he
			k = 1 + e + 2*math.Expm1(-h)/h
		}
	}
	alpha := -math.Expm1(-b.interval / b.options.WobbleSlowMS)
	previousPosition := start
	for i := range output {
		w := wobble + (1-wobble)*alpha
		x := progress + (wobble-progress)*f + velocity*e + (w-wobble)*k
		velocity = clamp(velocity*(e-he)+(wobble-progress)*hhe+(w-wobble)*f, 0, 1)
		progress = clamp(x, progress, 1)
		wobble = w
		position := modelMix(start, last.Position, progress)
		// Endpoint inclusion is bounded even for exceptional tuning or large lag.
		final := i == len(output)-1 || last.Position.Sub(position).Length()/b.options.WorldUnitsPerDIP <= b.options.PredictionSnapDIP
		if final {
			position = last.Position
		}
		attributes, nextCursor := b.attributes(position, cursor)
		cursor = nextCursor
		if final {
			attributes = last
		}
		attributes.Position, attributes.Time = position, last.Time
		direction := position.Sub(previousPosition)
		if direction.X == 0 && direction.Y == 0 {
			direction = state.direction
		}
		output[i] = Point{attributes, b.radius(attributes, state.missingFraction, direction)}
		previousPosition = position
		if final {
			return i + 1
		}
	}
	return len(output)
}

// Finish adds the same bounded catch-up used by Prediction and transfers the
// finalized buffers without copying. Invalid IDs leave the gesture usable.
func (b *StrokeBuilder) Finish(id StrokeID) (*Stroke, error) {
	if !b.active || id == 0 || uint64(id) == math.MaxUint64 {
		return nil, ErrInvalid
	}
	var tail [64]Point
	n := b.catchUp(tail[:b.options.MaxPredictionSteps])
	// Validate before ownership transfer, including extreme finite numeric ranges.
	for _, p := range tail[:n] {
		if p.Validate() != nil {
			return nil, ErrInvalid
		}
	}
	b.points = append(b.points, tail[:n]...)
	stroke := ownedStroke(id, PaintGroupID(id), b.brush, b.points, b.raw)
	b.points, b.raw = nil, nil
	b.stats.Steps += uint64(n)
	b.stats.LastSteps = n
	b.reset()
	return stroke, nil
}

// Cancel discards the gesture, retaining only private reusable capacity.
func (b *StrokeBuilder) Cancel() {
	b.points, b.raw = b.points[:0], b.raw[:0]
	b.stats.LastSteps = 0
	b.reset()
}

func (b *StrokeBuilder) reset() {
	b.active = false
	b.last, b.state = Sample{}, modelState{}
	b.head, b.count, b.base, b.cursor = 0, 0, 0, modelCursor{}
	b.stats.PredictionSteps = 0
}
